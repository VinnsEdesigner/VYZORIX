package middleware

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/idempotency"
)

// memIdempotency is an in-memory Repository, so the middleware can be exercised end to end
// without a database.
type memIdempotency struct {
	records map[string]*idempotency.IdempotencyRecord
	mu      sync.Mutex
}

func newMemIdempotency() *memIdempotency {
	return &memIdempotency{records: map[string]*idempotency.IdempotencyRecord{}}
}

func (m *memIdempotency) Get(_ context.Context, key string) (*idempotency.IdempotencyRecord, error) {
	if r, ok := m.records[key]; ok {
		return r, nil
	}

	return nil, idempotency.ErrNotFound
}

func (m *memIdempotency) Create(_ context.Context, r *idempotency.IdempotencyRecord) error {
	m.records[r.ID] = r

	return nil
}

func (m *memIdempotency) Delete(_ context.Context, key string) error {
	delete(m.records, key)

	return nil
}

func (m *memIdempotency) DeleteExpired(context.Context) (int64, error) { return 0, nil }
func (m *memIdempotency) Count(context.Context) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	return int64(len(m.records)), nil
}

func (m *memIdempotency) CountByPath(context.Context, string) (int64, error) { return 0, nil }

func (m *memIdempotency) GetByPath(context.Context, string, int, int) ([]*idempotency.IdempotencyRecord, error) {
	return nil, nil
}

// waitForRecord waits for the asynchronous store to land, since the record is written on a
// detached goroutine (the request context is cancelled by then).
func waitForRecord(t *testing.T, m *memIdempotency) *idempotency.IdempotencyRecord {
	t.Helper()

	for i := 0; i < 200; i++ {
		m.mu.Lock()
		for _, r := range m.records {
			m.mu.Unlock()

			return r
		}
		m.mu.Unlock()
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("no idempotency record was stored")

	return nil
}

// buildIdempotentRouter wires the middleware exactly as the server does: idempotency on the
// group, the handler behind it.
func buildIdempotentRouter(repo idempotency.Repository, handler gin.HandlerFunc) *gin.Engine {
	r := gin.New()
	group := r.Group("/v1")
	group.Use(GinIdempotency(IdempotencyConfig{
		Repository:   repo,
		HeaderName:   "X-Idempotency-Key",
		PathPrefixes: []string{"/v1/"},
		TTL:          24 * 60 * 60 * 1e9,
		Enabled:      true,
	}))
	group.POST("/things", handler)

	return r
}

func doPost(r *gin.Engine, key, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/v1/things", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Idempotency-Key", key)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	return rec
}

// TestIdempotencyReplaysTheSameRequest proves the core promise: the same key with the same
// body returns the first response and does not run the handler again.
func TestIdempotencyReplaysTheSameRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := newMemIdempotency()

	calls := 0
	r := buildIdempotentRouter(repo, func(c *gin.Context) {
		calls++
		c.JSON(http.StatusCreated, gin.H{"call": calls})
	})

	first := doPost(r, "key-abcdefgh", `{"a":1}`)
	if first.Code != http.StatusCreated || calls != 1 {
		t.Fatalf("first call: status=%d calls=%d", first.Code, calls)
	}

	waitForRecord(t, repo)

	second := doPost(r, "key-abcdefgh", `{"a":1}`)
	if calls != 1 {
		t.Fatalf("the handler ran again on replay: calls=%d", calls)
	}
	if second.Header().Get("X-Idempotency-Replay") != "true" {
		t.Fatal("a replay must be marked with X-Idempotency-Replay")
	}
	if second.Code != http.StatusCreated {
		t.Fatalf("replay status = %d, want the recorded %d", second.Code, http.StatusCreated)
	}
}

// TestIdempotencyRejectsKeyReuseWithDifferentBody is the guard for the silent-wrong-answer
// defect: the stored hash was the RESPONSE body, so reusing a key with a different payload
// replayed the first response as if it were the answer to the second request.
func TestIdempotencyRejectsKeyReuseWithDifferentBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := newMemIdempotency()

	calls := 0
	r := buildIdempotentRouter(repo, func(c *gin.Context) {
		calls++
		c.JSON(http.StatusCreated, gin.H{"call": calls})
	})

	doPost(r, "key-abcdefgh", `{"a":1}`)
	waitForRecord(t, repo)

	second := doPost(r, "key-abcdefgh", `{"a":2}`)

	if second.Code != http.StatusUnprocessableEntity {
		t.Fatalf("reused key with a different body: status = %d, want 422", second.Code)
	}
	if calls != 1 {
		t.Fatalf("the handler ran for the rejected request: calls=%d", calls)
	}
	if !strings.Contains(second.Body.String(), "different request body") {
		t.Fatalf("the refusal must say why: %s", second.Body.String())
	}
}
