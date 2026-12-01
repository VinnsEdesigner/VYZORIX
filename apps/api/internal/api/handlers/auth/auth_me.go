package auth

import (
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/dto"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"

	"github.com/gin-gonic/gin"
)

func orgInfosToOpenAPI(in []auth.OrganizationInfo) []openapi.OrganizationInfo {
	out := make([]openapi.OrganizationInfo, len(in))
	for i, o := range in {
		out[i] = openapi.OrganizationInfo{ID: o.ID, Name: o.Name, Role: o.Role}
	}
	return out
}

func orgInfoToOpenAPIPtr(in *dto.OrganizationInfo) *openapi.OrganizationInfo {
	if in == nil {
		return nil
	}
	return &openapi.OrganizationInfo{ID: in.ID, Name: in.Name, Role: in.Role}
}

// resolveMeOrganization picks the organisation /me reports.
//
// A session is authoritative: when it carries no organisation the answer is
// "none selected", never the last organisation the user touched — otherwise
// the client sends an X-Organization-ID the guard refuses. A credential
// without a session (a personal API key) has no server-side selection, so the
// last used organisation is the only hint it can offer.
func resolveMeOrganization(orgs []auth.OrganizationInfo, lastOrgID, sessionOrgID string, hasSession bool) *dto.OrganizationInfo {
	wanted := sessionOrgID
	if !hasSession {
		wanted = lastOrgID
	}
	if wanted == "" {
		return nil
	}

	for _, org := range orgs {
		if org.ID == wanted {
			return &dto.OrganizationInfo{ID: org.ID, Name: org.Name, Role: org.Role}
		}
	}

	return nil
}

// Compile-time references for swaggo-annotated openapi DTO types.
var _ openapi.MeResult

// MeHandler handles GET /v1/auth/me.
type MeHandler struct {
	authService *auth.AuthService
	presenter   *response.Presenter
	userRepo    user.Repository
}

// NewMeHandler creates a new MeHandler.
func NewMeHandler(authService *auth.AuthService, userRepo user.Repository, presenter *response.Presenter) *MeHandler {
	return &MeHandler{authService: authService, presenter: presenter, userRepo: userRepo}
}

// Handle handles GET /v1/auth/me.
// @Summary      Get current user
// @Description  Returns the authenticated user's profile and organization context
// @Tags         auth
// @Accept       json
// @Produce      json
// @Success      200  {object}  openapi.MeResult  "current user"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      500  {object}  openapi.ErrorResponse  "failed to get organizations"
// @Router       /auth/me [get]
func (h *MeHandler) Handle(c *gin.Context) {
	// Get user from context (set by cookieAuth middleware).
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "not authenticated")
		return
	}

	// Get user's organizations.
	orgs, err := h.authService.GetUserOrganizations(c.Request.Context(), user)
	if err != nil {
		h.presenter.InternalError(c, "failed to get organizations")
		return
	}

	// The session is the authority for organisation-scoped requests: the
	// OrganizationContext guard resolves the organisation from the session and
	// rejects a client header that disagrees with it. /me must therefore report
	// the SESSION's organisation. Reporting the last organisation the user
	// touched made the client send a header the guard then rejected with
	// "organization does not match the authenticated credential".
	sessionOrgID := ""
	hasSession := false
	if sess := middleware.GetSession(c); sess != nil {
		hasSession = true
		sessionOrgID = sess.SelectedOrganizationID
	}

	selectedOrg := resolveMeOrganization(orgs, user.LastOrganizationID, sessionOrgID, hasSession)

	// A credential with no organisation selected needs one: zero memberships
	// (create/join) or a selection that is no longer valid.
	needsOrg := len(orgs) == 0 || selectedOrg == nil

	// Last login is stored in its own column and is not part of the user row the
	// context carries, so read it here. A never-recorded value stays 0, which the
	// client renders as a dash rather than a fabricated time.
	var lastLoginAt int64
	if t, ok, err := h.userRepo.LastLoginAt(c.Request.Context(), user.ID); err == nil && ok {
		lastLoginAt = t.UnixMilli()
	}

	h.presenter.OK(c, openapi.MeResult{
		ID:                    user.ID,
		Email:                 user.Email,
		Name:                  user.Name,
		AvatarURL:             user.AvatarURL,
		MFAEnabled:            user.MFAEnabled,
		MFAEnrollmentRequired: auth.NeedsMFAEnrollment(user),
		EmailVerified:         user.EmailVerified,
		NeedsOrganization:     needsOrg,
		Organizations:         orgInfosToOpenAPI(orgs),
		LastOrganizationID:    user.LastOrganizationID,
		SelectedOrganization:  orgInfoToOpenAPIPtr(selectedOrg),
		CreatedAt:             user.CreatedAt.UnixMilli(),
		LastLoginAt:           lastLoginAt,
	})
}
