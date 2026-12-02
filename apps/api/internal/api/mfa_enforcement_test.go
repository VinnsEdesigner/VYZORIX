package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	authhandlers "github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/handlers/auth"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	appauth "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	apperrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	"github.com/gin-gonic/gin"
)

// stubMFARequirement is an organisation MFA policy reader with a fixed answer.
type stubMFARequirement struct {
	required bool
	err      error
}

func (s stubMFARequirement) MFARequired(context.Context, string) (bool, error) {
	return s.required, s.err
}

func identityMiddleware(u *user.User, orgID string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set(middleware.ContextKeyUser, u)
		if orgID != "" {
			c.Set(middleware.ContextKeyOrganizationID, orgID)
		}
		c.Next()
	}
}

func runGuard(t *testing.T, guard gin.HandlerFunc, u *user.User, orgID string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(identityMiddleware(u, orgID))
	r.GET("/guarded", guard, func(c *gin.Context) { c.Status(http.StatusNoContent) })
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/guarded", nil))
	return w
}

func errorCode(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var payload struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode error body: %v (%s)", err, w.Body.String())
	}
	return payload.Error.Code
}

func instanceUser(mfa bool) *user.User {
	u := &user.User{ID: "admin-1", Email: "admin@example.test", InstanceRole: permission.InstanceAdmin}
	if mfa {
		u.MFAEnabled = true
		u.MFASecret = "JBSWY3DPEHPK3PXP"
	}
	return u
}

func orgUser(mfa bool) *user.User {
	u := &user.User{
		ID:    "user-1",
		Email: "u@example.test",
		Memberships: []*organization.OrganizationMember{{
			ID:             "member-1",
			OrganizationID: "org-1",
			UserID:         "user-1",
			Role:           organization.RoleSuperAdmin,
			Lifecycle:      organization.MemberLifecycleActive,
		}},
	}
	if mfa {
		u.MFAEnabled = true
		u.MFASecret = "JBSWY3DPEHPK3PXP"
	}
	return u
}

func serverWithOrgMFA(required bool) *Server {
	svc := appauth.NewAuthService(nil, nil, nil, nil, nil, time.Hour)
	svc.SetMFARequirementSource(stubMFARequirement{required: required})
	return &Server{authHandlers: &authhandlers.AllHandlers{AuthService: svc}}
}

func TestInstanceGuardRequiresMFA(t *testing.T) {
	s := &Server{}

	t.Run("instance admin without MFA is refused with AUTH_MFA_REQUIRED", func(t *testing.T) {
		w := runGuard(t, s.requireInstanceScope(permission.ActionInstanceWrite), instanceUser(false), "")
		if w.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", w.Code)
		}
		if code := errorCode(t, w); code != string(apperrors.CodeAuthMFARequired) {
			t.Fatalf("code = %q, want %q", code, apperrors.CodeAuthMFARequired)
		}
	})

	t.Run("instance admin with MFA reaches the handler", func(t *testing.T) {
		w := runGuard(t, s.requireInstanceScope(permission.ActionInstanceWrite), instanceUser(true), "")
		if w.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204 (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("an ordinary member can still list and create organisations without MFA", func(t *testing.T) {
		// org.list / org.create are instance-scoped so a new account can bootstrap
		// its first organisation; they must not be held behind the admin MFA gate.
		member := &user.User{ID: "member-1", Email: "m@example.test"}
		for _, action := range []permission.Action{permission.ActionOrgList, permission.ActionOrgCreate} {
			w := runGuard(t, s.requireInstanceScope(action), member, "")
			if w.Code != http.StatusNoContent {
				t.Fatalf("%s: status = %d, want 204 (%s)", action, w.Code, w.Body.String())
			}
		}
	})

	t.Run("an instance admin can still bootstrap organisations before enrolling", func(t *testing.T) {
		w := runGuard(t, s.requireInstanceScope(permission.ActionOrgList), instanceUser(false), "")
		if w.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204 (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("a non-admin is refused for authority, not told about MFA", func(t *testing.T) {
		u := &user.User{ID: "plain-1"}
		w := runGuard(t, s.requireInstanceScope(permission.ActionInstanceWrite), u, "")
		if w.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", w.Code)
		}
		if code := errorCode(t, w); code == string(apperrors.CodeAuthMFARequired) {
			t.Fatal("non-admin must not receive AUTH_MFA_REQUIRED")
		}
	})
}

func TestOrgGuardRequiresMFAWhenPolicySaysSo(t *testing.T) {
	const scope = "org:*"

	t.Run("policy on and user unenrolled is refused", func(t *testing.T) {
		s := serverWithOrgMFA(true)
		w := runGuard(t, s.requireScope(permission.ActionSettingsWrite, scope), orgUser(false), "org-1")
		if w.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403 (%s)", w.Code, w.Body.String())
		}
		if code := errorCode(t, w); code != string(apperrors.CodeAuthMFARequired) {
			t.Fatalf("code = %q, want %q", code, apperrors.CodeAuthMFARequired)
		}
	})

	t.Run("policy on and user enrolled passes", func(t *testing.T) {
		s := serverWithOrgMFA(true)
		w := runGuard(t, s.requireScope(permission.ActionSettingsWrite, scope), orgUser(true), "org-1")
		if w.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204 (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("policy off leaves an unenrolled member working", func(t *testing.T) {
		s := serverWithOrgMFA(false)
		w := runGuard(t, s.requireScope(permission.ActionSettingsWrite, scope), orgUser(false), "org-1")
		if w.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204 (%s)", w.Code, w.Body.String())
		}
	})
}
