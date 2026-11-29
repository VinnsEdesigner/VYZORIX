package logs

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
)

// fakeReader records the query it was handed and returns fixed entries, so a test can
// assert on the scope filter the service built rather than on database behaviour.
type fakeReader struct {
	facets    *audit.Facets
	volume    *audit.Volume
	gotBy     audit.VolumeSeriesBy
	entries   []audit.Entry
	got       audit.Query
	gotBucket int64
}

func (f *fakeReader) List(_ context.Context, q audit.Query) ([]audit.Entry, error) {
	f.got = q

	return f.entries, nil
}

func (f *fakeReader) Facets(_ context.Context, q audit.Query) (*audit.Facets, error) {
	f.got = q
	if f.facets == nil {
		return &audit.Facets{}, nil
	}

	return f.facets, nil
}

func (f *fakeReader) Volume(_ context.Context, q audit.Query, by audit.VolumeSeriesBy, bucketMS int64) (*audit.Volume, error) {
	f.got = q
	f.gotBy = by
	f.gotBucket = bucketMS
	if f.volume == nil {
		return &audit.Volume{}, nil
	}

	return f.volume, nil
}

func entryAt(ms int64) audit.Entry {
	return audit.Entry{ID: "e", CreatedAt: time.UnixMilli(ms), Action: audit.ActionLoginSuccess}
}

// TestPersonalScopeFiltersByActor proves the personal read is scoped to the caller and never
// to an organisation: that is the whole reason it is safe without an org context.
func TestPersonalScopeFiltersByActor(t *testing.T) {
	reader := &fakeReader{}
	svc := NewActivityService(reader)

	if _, err := svc.List(context.Background(), ScopePersonal, ListRequest{UserID: "u-1", OrgID: "org-1"}); err != nil {
		t.Fatalf("List: %v", err)
	}

	if reader.got.UserID != "u-1" {
		t.Fatalf("UserID = %q, want u-1", reader.got.UserID)
	}
	if reader.got.OrgID != "" {
		t.Fatalf("OrgID = %q, want empty: personal scope must not also filter by org", reader.got.OrgID)
	}
}

// TestOrganizationScopeFiltersByOrg is the mirror: org scope filters by org and never by
// actor, so an admin sees the whole org rather than only their own rows.
func TestOrganizationScopeFiltersByOrg(t *testing.T) {
	reader := &fakeReader{}
	svc := NewActivityService(reader)

	if _, err := svc.List(context.Background(), ScopeOrganization, ListRequest{UserID: "u-1", OrgID: "org-1"}); err != nil {
		t.Fatalf("List: %v", err)
	}

	if reader.got.OrgID != "org-1" {
		t.Fatalf("OrgID = %q, want org-1", reader.got.OrgID)
	}
	if reader.got.UserID != "" {
		t.Fatalf("UserID = %q, want empty: org scope must not narrow to the caller", reader.got.UserID)
	}
}

// An org scope with no org is refused rather than silently reading everything.
func TestOrganizationScopeRequiresAnOrg(t *testing.T) {
	svc := NewActivityService(&fakeReader{})

	_, err := svc.List(context.Background(), ScopeOrganization, ListRequest{UserID: "u-1"})
	if !errors.Is(err, ErrScopeRequiresOrg) {
		t.Fatalf("err = %v, want ErrScopeRequiresOrg", err)
	}
}

// A personal scope with no caller is refused rather than matching every row with an empty id.
func TestPersonalScopeRequiresACaller(t *testing.T) {
	svc := NewActivityService(&fakeReader{})

	if _, err := svc.List(context.Background(), ScopePersonal, ListRequest{}); err == nil {
		t.Fatal("expected an error for personal scope with no caller")
	}
}

// TestListClampsLimitAndSignalsMore proves the page size is bounded and has_more comes from
// the extra row rather than a second count query.
func TestListClampsLimitAndSignalsMore(t *testing.T) {
	reader := &fakeReader{entries: []audit.Entry{
		entryAt(3000), entryAt(2000), entryAt(1000),
	}}
	svc := NewActivityService(reader)

	page, err := svc.List(context.Background(), ScopePersonal, ListRequest{UserID: "u-1", Limit: 2})
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	// The service asks for one more than the page size to detect a further page.
	if reader.got.Limit != 3 {
		t.Fatalf("repo limit = %d, want 3 (page size + 1)", reader.got.Limit)
	}
	if !page.HasMore {
		t.Fatal("HasMore = false, want true when an extra row exists")
	}
	if len(page.Entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(page.Entries))
	}
	if page.NextBefore != 2000 {
		t.Fatalf("NextBefore = %d, want 2000 (oldest returned)", page.NextBefore)
	}
}

// A limit above the cap is clamped, so a caller cannot ask for the whole table.
func TestListClampsTheUpperBound(t *testing.T) {
	reader := &fakeReader{}
	svc := NewActivityService(reader)

	if _, err := svc.List(context.Background(), ScopePersonal, ListRequest{UserID: "u-1", Limit: 100000}); err != nil {
		t.Fatalf("List: %v", err)
	}

	if reader.got.Limit != maxLimit+1 {
		t.Fatalf("repo limit = %d, want %d", reader.got.Limit, maxLimit+1)
	}
}

// Facets counts the whole window, so the page cursor must not leak into the count query.
func TestFacetsIgnoresThePageCursor(t *testing.T) {
	reader := &fakeReader{}
	svc := NewActivityService(reader)

	if _, err := svc.Facets(context.Background(), ScopePersonal, ListRequest{UserID: "u-1", Before: 5000, Limit: 10}); err != nil {
		t.Fatalf("Facets: %v", err)
	}

	if reader.got.Before != 0 {
		t.Fatalf("Before = %d, want 0: facets cover the window, not one page", reader.got.Before)
	}
	if reader.got.UserID != "u-1" {
		t.Fatalf("UserID = %q, want the caller", reader.got.UserID)
	}
}

// TestVolumeIgnoresPagingAndCursor proves the histogram describes the whole window: a page
// cursor or page size leaking into the aggregation would make the chart count only one page.
func TestVolumeIgnoresPagingAndCursor(t *testing.T) {
	reader := &fakeReader{}
	svc := NewActivityService(reader)

	_, err := svc.Volume(context.Background(), ScopePersonal, VolumeRequest{
		ListRequest: ListRequest{UserID: "u-1", Limit: 50, Before: 1234},
	})
	if err != nil {
		t.Fatalf("Volume: %v", err)
	}

	if reader.got.Limit != 0 || reader.got.Before != 0 || reader.got.Offset != 0 {
		t.Fatalf("paging leaked into the histogram: limit=%d before=%d offset=%d",
			reader.got.Limit, reader.got.Before, reader.got.Offset)
	}
	if reader.got.UserID != "u-1" {
		t.Fatalf("UserID = %q, want u-1", reader.got.UserID)
	}
}

// TestVolumeRejectsUnknownDimension proves the dimension is a closed set: an arbitrary string
// must never reach the SQL column interpolation.
func TestVolumeRejectsUnknownDimension(t *testing.T) {
	svc := NewActivityService(&fakeReader{})

	_, err := svc.Volume(context.Background(), ScopePersonal, VolumeRequest{
		ListRequest: ListRequest{UserID: "u-1"},
		By:          "result; DROP TABLE audit_logs",
	})
	if !errors.Is(err, ErrUnknownVolumeDimension) {
		t.Fatalf("err = %v, want ErrUnknownVolumeDimension", err)
	}
}

// TestVolumeChoosesBucketWidthForWindow proves a bounded window gets a bucket wide enough to
// keep the bucket count sane, and an unbounded one falls back to one minute.
func TestVolumeChoosesBucketWidthForWindow(t *testing.T) {
	from := time.UnixMilli(0)
	cases := []struct {
		from time.Time
		to   time.Time
		name string
		want int64
	}{
		{name: "unbounded", want: 60_000},
		{name: "one hour", from: from, to: from.Add(time.Hour), want: 60_000},
		{name: "one day", from: from, to: from.Add(24 * time.Hour), want: 3_600_000},
		{name: "one week", from: from, to: from.Add(7 * 24 * time.Hour), want: 6 * 3_600_000},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reader := &fakeReader{}
			svc := NewActivityService(reader)

			_, err := svc.Volume(context.Background(), ScopePersonal, VolumeRequest{
				ListRequest: ListRequest{UserID: "u-1", StartTime: tc.from, EndTime: tc.to},
			})
			if err != nil {
				t.Fatalf("Volume: %v", err)
			}
			if reader.gotBucket != tc.want {
				t.Fatalf("bucketMS = %d, want %d", reader.gotBucket, tc.want)
			}
		})
	}
}

// TestVolumePassesDimensionThrough proves a valid dimension reaches the repository.
func TestVolumePassesDimensionThrough(t *testing.T) {
	reader := &fakeReader{}
	svc := NewActivityService(reader)

	_, err := svc.Volume(context.Background(), ScopePersonal, VolumeRequest{
		ListRequest: ListRequest{UserID: "u-1"},
		By:          string(audit.VolumeByActor),
	})
	if err != nil {
		t.Fatalf("Volume: %v", err)
	}
	if reader.gotBy != audit.VolumeByActor {
		t.Fatalf("by = %q, want %q", reader.gotBy, audit.VolumeByActor)
	}
}
