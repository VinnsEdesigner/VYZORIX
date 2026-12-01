package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	apperrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	"github.com/gin-gonic/gin"
)

func runLogScopeGuard(t *testing.T, s *Server, u *user.User, orgID, scope string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(identityMiddleware(u, orgID))
	r.GET("/logs", s.requireLogScope(), func(c *gin.Context) { c.Status(http.StatusNoContent) })

	target := "/logs"
	if scope != "" {
		target += "?scope=" + scope
	}

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))

	return w
}

// The Logs page is three authorities behind one URL. The old route guard was
// instance-only, so an ordinary member could not even read their own activity.
func TestLogScopeGuard(t *testing.T) {
	orgServer := serverWithOrgMFA(false)
	plain := &user.User{ID: "member-1", Email: "m@example.test"}

	t.Run("personal log needs only a signed-in account", func(t *testing.T) {
		w := runLogScopeGuard(t, orgServer, plain, "", "")
		if w.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204 (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("organisation log needs the org context", func(t *testing.T) {
		w := runLogScopeGuard(t, orgServer, orgUser(false), "", "organization")
		if w.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400 (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("organisation log is readable by an org admin", func(t *testing.T) {
		w := runLogScopeGuard(t, orgServer, orgUser(false), "org-1", "organization")
		if w.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204 (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("instance log is refused for an ordinary member", func(t *testing.T) {
		w := runLogScopeGuard(t, &Server{}, plain, "", "instance")
		if w.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403 (%s)", w.Code, w.Body.String())
		}
		if code := errorCode(t, w); code == string(apperrors.CodeAuthMFARequired) {
			t.Fatal("a member must not be told about MFA on an instance log read")
		}
	})

	t.Run("instance log is readable by an enrolled instance admin", func(t *testing.T) {
		w := runLogScopeGuard(t, &Server{}, instanceUser(true), "", "instance")
		if w.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204 (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("instance log requires MFA from an instance admin", func(t *testing.T) {
		w := runLogScopeGuard(t, &Server{}, instanceUser(false), "", "instance")
		if w.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403 (%s)", w.Code, w.Body.String())
		}
		if code := errorCode(t, w); code != string(apperrors.CodeAuthMFARequired) {
			t.Fatalf("code = %q, want %q", code, apperrors.CodeAuthMFARequired)
		}
	})
}
