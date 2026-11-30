package organization

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	orgdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage"
	"github.com/google/uuid"
)

// limitsService builds the real service over a real migrated database, so the
// caps are exercised against the same queries production runs.
func limitsService(t *testing.T) (*OrganizationService, *storage.OrganizationStorage, *storage.MemberStorage) {
	t.Helper()

	cfg := storage.DefaultConfig(filepath.Join(t.TempDir(), "org-limits.db"))
// These tests use synthetic user IDs; FK enforcement would reject the owner
// membership, so turn it off for the caps check (it is on in production).
cfg.ForeignKeys = false
db, err := storage.Open(cfg)
	if err != nil {
		t.Fatalf("open storage: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	orgRepo := storage.NewOrganizationStorage(db.DB())
	memberRepo := storage.NewMemberStorage(db.DB())

	svc := NewOrganizationService(orgRepo, memberRepo, nil, nil, nil, nil, nil, nil, db.TxManager(), nil)

	return svc, orgRepo, memberRepo
}

func createOrg(t *testing.T, svc *OrganizationService, userID, name string) error {
	t.Helper()

	_, err := svc.CreateOrganization(context.Background(), userID, name, "", 0, "super_admin")

	return err
}

// TestCreateOrganization_CreationCap pins the ownership cap: a user may create
// two organisations and no more, whatever else they are a member of.
func TestCreateOrganization_CreationCap(t *testing.T) {
	svc, _, _ := limitsService(t)

	for i, name := range []string{"first", "second"} {
		if err := createOrg(t, svc, "user-1", name); err != nil {
			t.Fatalf("create %s (org %d): %v", name, i+1, err)
		}
	}

	err := createOrg(t, svc, "user-1", "third")
	if !errors.Is(err, ErrMaxCreatedOrgsReached) {
		t.Fatalf("third organisation: got %v, want ErrMaxCreatedOrgsReached", err)
	}
}

// TestCreateOrganization_MembershipCap covers the other axis: a user who was
// invited into four organisations and created one cannot create a second,
// because that would make six active memberships.
func TestCreateOrganization_MembershipCap(t *testing.T) {
	svc, orgRepo, memberRepo := limitsService(t)
	ctx := context.Background()

	// user-1 creates one organisation (created=1, active=1).
	if err := createOrg(t, svc, "user-1", "mine"); err != nil {
		t.Fatalf("create own org: %v", err)
	}

	// Four more organisations owned by other users, with user-1 invited in.
	for i := 0; i < 4; i++ {
		owner := "owner-" + string(rune('a'+i))
		org := orgdomain.NewOrganization(uuid.New().String(), "invited-"+string(rune('a'+i)), owner)
		if err := orgRepo.Create(ctx, org); err != nil {
			t.Fatalf("seed org: %v", err)
		}
		member := orgdomain.NewMember(uuid.New().String(), org.ID, owner, orgdomain.RoleSuperAdmin)
		if err := memberRepo.Create(ctx, member); err != nil {
			t.Fatalf("seed owner membership: %v", err)
		}
		member = orgdomain.NewMember(uuid.New().String(), org.ID, "user-1", orgdomain.RoleAdmin)
		if err := memberRepo.Create(ctx, member); err != nil {
			t.Fatalf("seed invited membership: %v", err)
		}
	}

	// created=1 (under the creation cap) but active=5 (at the membership cap).
	err := createOrg(t, svc, "user-1", "one-too-many")
	if !errors.Is(err, ErrMaxActiveMembershipsReached) {
		t.Fatalf("create at 5 memberships: got %v, want ErrMaxActiveMembershipsReached", err)
	}
}

// TestCreateOrganization_InvitedUserStillCanBeMember is the requirement that the
// creation cap must not stop a user joining by invitation: at the creation cap
// with room left under the membership cap, a further membership is fine.
func TestCreateOrganization_InvitedUserStillCanBeMember(t *testing.T) {
	svc, orgRepo, memberRepo := limitsService(t)
	ctx := context.Background()

	for _, name := range []string{"one", "two"} {
		if err := createOrg(t, svc, "user-1", name); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}

	// Someone else's organisation invites user-1 in.
	org := orgdomain.NewOrganization(uuid.New().String(), "someone-elses", "owner-x")
	if err := orgRepo.Create(ctx, org); err != nil {
		t.Fatalf("seed org: %v", err)
	}
	if err := memberRepo.Create(ctx, orgdomain.NewMember(uuid.New().String(), org.ID, "owner-x", orgdomain.RoleSuperAdmin)); err != nil {
		t.Fatalf("seed owner: %v", err)
	}
	if err := memberRepo.Create(ctx, orgdomain.NewMember(uuid.New().String(), org.ID, "user-1", orgdomain.RoleAdmin)); err != nil {
		t.Fatalf("a user at the creation cap must still be able to join: %v", err)
	}

	orgs, err := orgRepo.ListByUser(ctx, "user-1")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(orgs) != 3 {
		t.Fatalf("expected 3 active memberships, got %d", len(orgs))
	}
}
