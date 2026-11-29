package api

import (
	"slices"
	"time"

	appOrganization "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
	"github.com/gin-gonic/gin"
)

// policyContextKey is the gin context key under which a request's resolved
// policy is cached.
const policyContextKey = "org_policy_effective"

// orgPolicies returns the organisation's effective policy for this request,
// resolving it at most once.
//
// The scope guard runs on every gated route, so an uncached read would be one
// query per guard per request. The cache is per request, not per process: a
// policy change must take effect on the next request rather than on restart, so
// a process-level cache would be wrong here.
func (s *Server) orgPolicies(c *gin.Context, orgID string) (map[string]appOrganization.Resolved, error) {
	if cached, ok := c.Get(policyContextKey); ok {
		if resolved, isMap := cached.(map[string]appOrganization.Resolved); isMap {
			return resolved, nil
		}
	}

	resolved, err := s.policyService.Effective(c.Request.Context(), orgID)
	if err != nil {
		return nil, err
	}

	c.Set(policyContextKey, resolved)

	return resolved, nil
}

// capabilityDisabled reports whether the organisation has switched off action.
//
// A read error is returned rather than treated as "nothing disabled": the caller
// decides, and the guard fails closed on it. Silently returning false here would
// turn a database blip into a policy bypass.
func (s *Server) capabilityDisabled(c *gin.Context, orgID string, action permission.Action) (bool, error) {
	if s.policyService == nil || orgID == "" {
		return false, nil
	}

	resolved, err := s.orgPolicies(c, orgID)
	if err != nil {
		return false, err
	}

	// The union of the permanent list and whatever a schedule switches off right
	// now. One call, so the guard cannot disagree with the capability report about
	// what is off.
	disabled := appOrganization.DisabledCapabilitiesFrom(resolved, time.Now())

	return slices.Contains(disabled, string(action)), nil
}

// filterDisabledCapabilities removes the actions the organisation has switched
// off from a permission set. It is used by the capability report so the console
// never offers a capability the guard would refuse.
//
// It fails closed: if the policy cannot be read, nothing is advertised. The guard
// refuses every gated action in that state, so reporting the unfiltered set would
// break the "shown ⇒ allowed" invariant the report exists to keep.
func (s *Server) filterDisabledCapabilities(c *gin.Context, orgID string, perms permission.ScopedPermissions) permission.ScopedPermissions {
	if s.policyService == nil || orgID == "" {
		return perms
	}

	resolved, err := s.orgPolicies(c, orgID)
	if err != nil {
		return nil
	}

	disabled := appOrganization.DisabledCapabilitiesFrom(resolved, time.Now())
	if len(disabled) == 0 {
		return perms
	}

	out := make(permission.ScopedPermissions, 0, len(perms))

	for _, p := range perms {
		if slices.Contains(disabled, string(p.Action)) {
			continue
		}
		out = append(out, p)
	}

	return out
}
