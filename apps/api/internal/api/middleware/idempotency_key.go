// Package middleware provides HTTP middleware.
package middleware

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/responses"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/idempotency"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/session"
	"github.com/gin-gonic/gin"
)

// IdempotencyConfig holds configuration for idempotency middleware.
type IdempotencyConfig struct {
	Repository    idempotency.Repository
	HeaderName    string
	Paths         []string // Explicit paths to apply idempotency (exact match).
	PathPrefixes  []string // Path prefixes to apply idempotency (prefix match).
	PathPatterns  []string // Regex patterns to apply idempotency.
	ExcludedPaths []string // Paths to exclude from idempotency.
	TTL           time.Duration
	Enabled       bool
}

// DefaultIdempotencyConfig returns the default idempotency configuration.
func DefaultIdempotencyConfig() IdempotencyConfig {
	return IdempotencyConfig{
		TTL:          24 * time.Hour,
		HeaderName:   "X-Idempotency-Key",
		Enabled:      true,
		PathPrefixes: []string{"/v1/", "/api/v1/"},
		ExcludedPaths: []string{
			"/v1/auth/login",
			"/v1/auth/register",
			"/v1/auth/csrf-token",
			"/v1/auth/refresh",
			"/v1/auth/logout",
			"/health",
			"/healthz",
			"/metrics",
		},
	}
}

// compiledPattern holds a compiled regex for path matching.
type compiledPattern struct {
	pattern *regexp.Regexp
	raw     string
}

// GinIdempotency returns a Gin middleware that handles idempotency keys.
// It applies idempotency handling to POST/PUT/PATCH requests on configured paths.
func GinIdempotency(config IdempotencyConfig) func(c *gin.Context) {
	if config.TTL == 0 {
		config.TTL = 24 * time.Hour
	}
	if config.HeaderName == "" {
		config.HeaderName = "X-Idempotency-Key"
	}

	// Pre-compile regex patterns for efficiency.
	compiledPatterns := compilePatterns(config.PathPatterns)

	return func(c *gin.Context) {
		if !config.Enabled {
			c.Next()
			return
		}

		if !isIdempotentMethod(c.Request.Method) {
			c.Next()
			return
		}

		path := c.Request.URL.Path
		if isPathExcluded(path, config.ExcludedPaths) {
			c.Next()
			return
		}

		if !isPathSupported(path, config.Paths, config.PathPrefixes, compiledPatterns) {
			c.Next()
			return
		}

		rawKey := c.GetHeader(config.HeaderName)
		if rawKey == "" {
			c.Next()
			return
		}

		if err := ValidateIdempotencyKey(rawKey); err != nil {
			responses.RespondStructuredAbort(c, http.StatusBadRequest,

				err.Error(),
			)
			return
		}

		// Namespace the stored key by the authenticated principal and the target
		// path. Without this the record is keyed by the caller-supplied header
		// alone, so (a) two tenants that choose the same idempotency key collide,
		// and the second caller replays the first tenant's cached response, and
		// (b) a key reused across different endpoints on the same principal
		// replays an unrelated response. Principal is org (tenant) plus client/API
		// key for device requests; both are empty for unauthenticated paths, which
		// then fall back to path-scoping only.
		scopedKey := idempotencyScopeKey(c, path, rawKey)

		handleIdempotentRequest(c, config, path, scopedKey)
	}
}

// idempotencyScopeKey derives a tenant-scoped, path-scoped idempotency key from
// the caller-supplied header value. It never returns the raw header, so two
// tenants cannot collide on the same user-chosen key.
//
// The organisation is read the same way OrganizationContext reads it, including the
// session fallback. That fallback matters because idempotency is registered on the tenant
// group BEFORE the per-route org middleware, so on a cookie request the context org is not
// set yet. Reading only the context would scope such a key by path alone, and two tenants
// sending the same key on the same endpoint would collide — the second replaying the first
// tenant's response.
func idempotencyScopeKey(c *gin.Context, path, rawKey string) string {
	principal := idempotencyPrincipal(c) + "\x00" + c.GetHeader("X-Client-ID")
	sum := sha256.Sum256([]byte(principal + "\x00" + path + "\x00" + rawKey))

	return hex.EncodeToString(sum[:])
}

// idempotencyPrincipal resolves the tenant the key belongs to: the context org when a
// middleware has already set it, otherwise the session's selected organisation.
func idempotencyPrincipal(c *gin.Context) string {
	if orgID := GetOrganizationID(c); orgID != "" {
		return orgID
	}

	if sessVal, exists := c.Get("session"); exists {
		if sess, ok := sessVal.(*session.Session); ok {
			return sess.SelectedOrganizationID
		}
	}

	return ""
}

// compilePatterns pre-compiles regex patterns for efficiency.
func compilePatterns(patterns []string) []compiledPattern {
	var compiled []compiledPattern
	for _, p := range patterns {
		re, err := regexp.Compile(p)
		if err == nil {
			compiled = append(compiled, compiledPattern{pattern: re, raw: p})
		}
	}
	return compiled
}

// isIdempotentMethod returns true if the method should be idempotent.
func isIdempotentMethod(method string) bool {
	return method == http.MethodPost || method == http.MethodPatch || method == http.MethodPut || method == http.MethodDelete
}

// isPathExcluded returns true if the path should be excluded from idempotency.
func isPathExcluded(path string, excludedPaths []string) bool {
	for _, excl := range excludedPaths {
		if excl == path || strings.HasPrefix(path, excl+"/") {
			return true
		}
	}
	return false
}

// isPathSupported returns true if the path should have idempotency applied.
func isPathSupported(path string, explicitPaths, prefixes []string, patterns []compiledPattern) bool {
	// If no constraints, apply to all.
	if len(explicitPaths) == 0 && len(prefixes) == 0 && len(patterns) == 0 {
		return true
	}

	for _, p := range explicitPaths {
		if p == path {
			return true
		}
	}

	for _, prefix := range prefixes {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}

	for _, cp := range patterns {
		if cp.pattern.MatchString(path) {
			return true
		}
	}

	return false
}

// handleIdempotentRequest handles the idempotent request processing.
func handleIdempotencyCache(c *gin.Context, config IdempotencyConfig, key string) *idempotency.IdempotencyRecord {
	if config.Repository == nil {
		return nil
	}

	record, err := config.Repository.Get(c.Request.Context(), key)
	if err != nil {
		return nil
	}

	return record
}

// handleIdempotentRequest processes the idempotent request.
func handleIdempotentRequest(c *gin.Context, config IdempotencyConfig, path, key string) {
	// The request body is read once and restored, so the handler still sees it. Its hash is
	// what makes a key safe to reuse: the same key with a different payload is a different
	// request, and must be refused rather than answered with the first response.
	requestHash := hashRequest(c.Request.Method, path, captureRequestBody(c))

	if record := handleIdempotencyCache(c, config, key); record != nil {
		// A reused key with a different body is a client mistake, and replaying the first
		// response would silently discard the second request's intent.
		if record.Hash != "" && record.Hash != requestHash {
			responses.RespondStructuredAbort(c, http.StatusUnprocessableEntity,
				"this idempotency key was already used with a different request body")

			return
		}

		c.Header("X-Idempotency-Replay", "true")
		c.Header("Content-Type", record.ContentType)
		c.Header("X-Idempotency-Recorded-At", record.CreatedAt.Format(time.RFC3339))
		if record.TTLRemaining() > 0 {
			c.Header("X-Idempotency-Expires-In", record.TTLRemaining().String())
		}
		c.Data(record.StatusCode, record.ContentType, record.ResponseBody)
		c.Abort()

		return
	}

	// The original writer is restored before this middleware returns, so nothing downstream
	// keeps a reference to the recorder.
	original := c.Writer
	recorder := &responseRecorder{
		ResponseWriter: original,
		statusCode:     http.StatusOK,
		body:           bytes.NewBuffer(nil),
	}
	c.Writer = recorder

	c.Next()

	c.Writer = original

	storeIdempotencyRecord(c, config, path, key, requestHash, recorder)
}

// hashRequest fingerprints the request a key was used for.
func hashRequest(method, path string, body []byte) string {
	sum := sha256.Sum256(append([]byte(method+"\x00"+path+"\x00"), body...))

	return hex.EncodeToString(sum[:])
}

// captureRequestBody reads and restores the request body.
func captureRequestBody(c *gin.Context) []byte {
	if c.Request.Body == nil {
		return nil
	}
	bodyBytes, _ := io.ReadAll(c.Request.Body)
	c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
	return bodyBytes
}

// storeIdempotencyRecord stores the response for future replay.
func storeIdempotencyRecord(c *gin.Context, config IdempotencyConfig, path, key, requestHash string, recorder *responseRecorder) {
	if config.Repository == nil {
		return
	}

	// Store records for successful responses (2xx) and also for 4xx client errors.
	// to prevent duplicate processing of invalid requests.
	if recorder.statusCode < 200 || recorder.statusCode >= 500 {
		return
	}

	body := recorder.body.Bytes()

	record := &idempotency.IdempotencyRecord{
		ID:             key,
		Method:         c.Request.Method,
		Path:           path,
		Hash:           requestHash,
		StatusCode:     recorder.statusCode,
		ResponseBody:   body,
		CreatedAt:      time.Now(),
		ExpiresAt:      time.Now().Add(config.TTL),
		ContentType:    recorder.contentType,
		ClientIP:       c.ClientIP(),
		UserAgent:      c.Request.UserAgent(),
		OrganizationID: GetOrganizationID(c),
	}

	go func() {
		// The request context (c.Request.Context()) is cancelled the moment the.
		// response is written and the handler returns. Storage backends that honor.
		// context cancellation — notably Turso libSQL over HTTP — would abort the.
		// INSERT, silently dropping the idempotency record and defeating replay on.
		// the next request. Use a detached context with a bounded timeout so the.
		// record is durably persisted independent of the request lifecycle.
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := config.Repository.Create(ctx, record); err != nil {
			fmt.Printf("idempotency: failed to store record key=%s: %v\n", key, err)
		}
	}()
}

// responseRecorder captures the response for idempotency storage.
type responseRecorder struct {
	gin.ResponseWriter
	body        *bytes.Buffer
	contentType string
	statusCode  int
}

func (r *responseRecorder) WriteHeader(code int) {
	r.statusCode = code
	// Capture Content-Type when it's set.
	if ct := r.Header().Get("Content-Type"); ct != "" {
		r.contentType = ct
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *responseRecorder) Write(b []byte) (int, error) {
	r.body.Write(b)
	return r.ResponseWriter.Write(b)
}

// ValidateIdempotencyKey validates an idempotency key format.
// Returns an error description if invalid.
func ValidateIdempotencyKey(key string) error {
	if key == "" {
		return fmt.Errorf("idempotency key is required")
	}
	if len(key) < 8 {
		return fmt.Errorf("idempotency key must be at least 8 characters")
	}
	if len(key) > 128 {
		return fmt.Errorf("idempotency key must not exceed 128 characters")
	}
	// Allow alphanumeric, hyphens, underscores.
	for _, c := range key {
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '-' && c != '_' {
			return fmt.Errorf("idempotency key contains invalid characters")
		}
	}
	return nil
}
