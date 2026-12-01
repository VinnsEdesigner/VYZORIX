package auth

import (
	"testing"

	appauth "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
)

func TestResolveMeOrganization(t *testing.T) {
	orgs := []appauth.OrganizationInfo{
		{ID: "org-a", Name: "A", Role: "admin"},
		{ID: "org-b", Name: "B", Role: "super_admin"},
	}

	t.Run("the session organisation wins over the last used one", func(t *testing.T) {
		got := resolveMeOrganization(orgs, "org-a", "org-b", true)
		if got == nil || got.ID != "org-b" {
			t.Fatalf("got %+v, want org-b", got)
		}
	})

	t.Run("a session with no selection does not fall back to the last used", func(t *testing.T) {
		// Reporting the last organisation here is what made the client send an
		// X-Organization-ID the OrganizationContext guard rejects.
		if got := resolveMeOrganization(orgs, "org-a", "", true); got != nil {
			t.Fatalf("got %+v, want nil", got)
		}
	})

	t.Run("a credential without a session uses the last used organisation", func(t *testing.T) {
		got := resolveMeOrganization(orgs, "org-a", "", false)
		if got == nil || got.ID != "org-a" {
			t.Fatalf("got %+v, want org-a", got)
		}
	})

	t.Run("an organisation the user no longer belongs to resolves to none", func(t *testing.T) {
		if got := resolveMeOrganization(orgs, "org-gone", "", false); got != nil {
			t.Fatalf("got %+v, want nil", got)
		}
	})
}
