package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/session"
)

// TestIdempotencyScopeUsesSessionOrgBeforeContext proves the idempotency scope key finds the
// tenant on a SESSION request even though no middleware has set the context org yet.
//
// This is the ordering defect: idempotency is registered on the tenant group BEFORE the
// per-route OrganizationContext middleware. Reading only ContextKeyOrganizationID therefore
// produced an empty tenant for every cookie request, and two organisations sending the same
// idempotency key on the same endpoint hashed to the same stored key — the second replayed
// the first organisation's response.
//
// The existing scope tests could not catch this because they set the context org by hand.
// This one models the real chain: a session, no context org, and a call to the scope key.
func TestIdempotencyScopeUsesSessionOrgBeforeContext(t *testing.T) {
	gin.SetMode(gin.TestMode)

	build := func(orgID string) string {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/devices/dev-1/tags", nil)
		// The session is what cookie auth stores; the org context has NOT run yet.
		c.Set("session", &session.Session{SelectedOrganizationID: orgID})

		return idempotencyScopeKey(c, "/v1/devices/dev-1/tags", "same-user-key")
	}

	if a, b := build("org-1"), build("org-2"); a == b {
		t.Fatal("the scope key ignored the session org: two tenants collide on the same key")
	}

	// And it must match what the context-based path produces for the same org, so a request
	// is not replayed differently before and after the org middleware has run.
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/devices/dev-1/tags", nil)
	c.Set(ContextKeyOrganizationID, "org-1")
	if idempotencyScopeKey(c, "/v1/devices/dev-1/tags", "same-user-key") != build("org-1") {
		t.Fatal("session-scoped and context-scoped keys disagree for the same org")
	}
}

// A request with neither a session nor a context org must not silently share one bucket with
// every other anonymous request when a client id is present — it scopes by client instead.
func TestIdempotencyScopeWithoutTenantStillScopesByClient(t *testing.T) {
	gin.SetMode(gin.TestMode)

	build := func(clientID string) string {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/device/inbox", nil)
		c.Request.Header.Set("X-Client-ID", clientID)

		return idempotencyScopeKey(c, "/v1/device/inbox", "key-1")
	}

	if build("client-1") == build("client-2") {
		t.Fatal("anonymous requests from different clients must not share an idempotency bucket")
	}
}
