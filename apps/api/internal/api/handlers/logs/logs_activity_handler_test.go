package logshandler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
)

// TestEntryJSONPrefersEmailOverID proves the actor reads as a person, not an opaque id,
// when an email is available — and falls back to the id when it is not.
func TestEntryJSONPrefersEmailOverID(t *testing.T) {
	withEmail := toEntryJSON(audit.Entry{
		ID: "e1", CreatedAt: time.UnixMilli(1000), Action: audit.ActionLoginSuccess,
		Result: audit.ResultSuccess, UserID: "u-1", ActorEmail: "a@example.com",
	})
	if withEmail.Actor != "a@example.com" {
		t.Fatalf("actor = %q, want the email", withEmail.Actor)
	}

	withoutEmail := toEntryJSON(audit.Entry{ID: "e2", UserID: "u-2"})
	if withoutEmail.Actor != "u-2" {
		t.Fatalf("actor = %q, want the user id as a fallback", withoutEmail.Actor)
	}
}

// TestEntryJSONExposesNoTokenField is the guard for the write-only-credential rule: the wire
// row is the whole surface a client sees, so it must carry no field that could hold a secret
// value. Metadata passes through (already redacted at write time) but is not a token channel.
func TestEntryJSONExposesNoTokenField(t *testing.T) {
	out := toEntryJSON(audit.Entry{ID: "e1", Metadata: map[string]string{"device_id": "d1"}})

	encoded, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var fields map[string]any
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	for _, forbidden := range []string{"token", "secret", "password", "credential"} {
		if _, present := fields[forbidden]; present {
			t.Fatalf("wire row carries a %q field", forbidden)
		}
	}
}

// TestScopeRejectsUnknownValue proves a typo is a 400 rather than silently defaulting to a
// scope the caller did not ask for.
func TestScopeRejectsUnknownValue(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/logs?scope=everything", nil)

	h := &Handler{presenter: response.NewPresenter(nil, nil, nil)}
	if _, ok := h.scopeFor(c); ok {
		t.Fatal("scopeFor accepted an unknown scope")
	}
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

// TestOrganizationScopeNeedsAnOrg proves the org scope refuses to run with no org context
// rather than falling back to the personal slice.
func TestOrganizationScopeNeedsAnOrg(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/logs?scope=organization", nil)

	h := &Handler{presenter: response.NewPresenter(nil, nil, nil)}
	if _, ok := h.scopeFor(c); ok {
		t.Fatal("scopeFor accepted organization scope with no org context")
	}
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

// TestPersonalScopeNeedsNothing proves the default scope resolves with no org, which is the
// requirement that personal logs work without an organisation.
func TestPersonalScopeNeedsNothing(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/logs", nil)

	h := &Handler{presenter: response.NewPresenter(nil, nil, nil)}
	scope, ok := h.scopeFor(c)
	if !ok {
		t.Fatal("scopeFor refused the default personal scope")
	}
	if scope != "personal" {
		t.Fatalf("scope = %q, want personal", scope)
	}
}

// TestWindowReadsEpochMillis proves from/to are parsed, and that an unparsable value degrades
// to "unbounded" instead of failing the read.
func TestWindowReadsEpochMillis(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cases := []struct {
		name     string
		query    string
		wantFrom int64
		wantTo   int64
	}{
		{name: "both", query: "?from=1000&to=2000", wantFrom: 1000, wantTo: 2000},
		{name: "from only", query: "?from=1500", wantFrom: 1500},
		{name: "garbage ignored", query: "?from=abc&to=xyz"},
		{name: "zero ignored", query: "?from=0&to=0"},
		{name: "absent", query: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodGet, "/v1/logs/volume"+tc.query, nil)

			from, to := window(c)

			var gotFrom, gotTo int64
			if !from.IsZero() {
				gotFrom = from.UnixMilli()
			}
			if !to.IsZero() {
				gotTo = to.UnixMilli()
			}

			if gotFrom != tc.wantFrom || gotTo != tc.wantTo {
				t.Fatalf("window = (%d, %d), want (%d, %d)", gotFrom, gotTo, tc.wantFrom, tc.wantTo)
			}
		})
	}
}

// TestByOrDefaultNamesTheDimension proves a client always learns which dimension the histogram
// used, so it can label its legend without guessing.
func TestByOrDefaultNamesTheDimension(t *testing.T) {
	if got := byOrDefault(""); got != string(audit.VolumeByResult) {
		t.Fatalf("default by = %q, want %q", got, audit.VolumeByResult)
	}
	if got := byOrDefault("actor"); got != "actor" {
		t.Fatalf("by = %q, want actor", got)
	}
}

// TestBucketWidthFallsBackToTheAggregatedWidth proves the response reports the width actually
// used when the caller did not ask for one.
func TestBucketWidthFallsBackToTheAggregatedWidth(t *testing.T) {
	v := &audit.Volume{Buckets: []audit.VolumeBucket{{Start: 0, End: 60_000}}}

	if got := bucketWidth(v, 0); got != 60_000 {
		t.Fatalf("derived width = %d, want 60000", got)
	}
	if got := bucketWidth(v, 5_000); got != 5_000 {
		t.Fatalf("requested width = %d, want 5000", got)
	}
	if got := bucketWidth(&audit.Volume{}, 0); got != 0 {
		t.Fatalf("empty width = %d, want 0", got)
	}
}

// fakeActors is a stand-in for the user repository, counting lookups so a test can prove the
// per-request cache collapses a page of rows by one person into a single query.
type fakeActors struct {
	byID  map[string]string
	calls int
}

func (f *fakeActors) FindByID(_ context.Context, id string) (*user.User, error) {
	f.calls++

	email, ok := f.byID[id]
	if !ok {
		return nil, errors.New("not found")
	}

	return &user.User{ID: id, Email: email}, nil
}

// TestActorForPrefersTheStoredEmail proves a row that already carries an email is not
// re-resolved: the recorded value is the truth, even if the address has since changed.
func TestActorForPrefersTheStoredEmail(t *testing.T) {
	actors := &fakeActors{byID: map[string]string{"u-1": "new@example.com"}}
	h := NewHandler(nil, nil).WithActorLookup(actors)

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/logs", nil)

	got := h.actorFor(c, audit.Entry{UserID: "u-1", ActorEmail: "old@example.com"}, map[string]string{})

	if got != "old@example.com" {
		t.Fatalf("actor = %q, want the stored email", got)
	}
	if actors.calls != 0 {
		t.Fatalf("lookup ran %d times, want 0 when the email is stored", actors.calls)
	}
}

// TestActorForResolvesLegacyRows proves a row written before the email was recorded is named
// correctly, so the 263 historical entries read as people rather than opaque ids.
func TestActorForResolvesLegacyRows(t *testing.T) {
	actors := &fakeActors{byID: map[string]string{"op-dev-0001": "dev@vyzorix.local"}}
	h := NewHandler(nil, nil).WithActorLookup(actors)

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/logs", nil)

	got := h.actorFor(c, audit.Entry{UserID: "op-dev-0001"}, map[string]string{})

	if got != "dev@vyzorix.local" {
		t.Fatalf("actor = %q, want the resolved email", got)
	}
}

// TestActorForCachesPerRequest proves a page of rows by one person costs one lookup, not one
// per row.
func TestActorForCachesPerRequest(t *testing.T) {
	actors := &fakeActors{byID: map[string]string{"u-1": "a@example.com"}}
	h := NewHandler(nil, nil).WithActorLookup(actors)

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/logs", nil)

	cache := map[string]string{}
	for i := 0; i < 5; i++ {
		h.actorFor(c, audit.Entry{UserID: "u-1"}, cache)
	}

	if actors.calls != 1 {
		t.Fatalf("lookup ran %d times for 5 rows, want 1", actors.calls)
	}
}

// TestActorForFallsBackToTheID proves an unresolvable actor still shows something rather than
// a blank cell: the id is more useful than nothing.
func TestActorForFallsBackToTheID(t *testing.T) {
	h := NewHandler(nil, nil).WithActorLookup(&fakeActors{byID: map[string]string{}})

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/logs", nil)

	if got := h.actorFor(c, audit.Entry{UserID: "ghost"}, map[string]string{}); got != "ghost" {
		t.Fatalf("actor = %q, want the raw id as a fallback", got)
	}
}

// TestActorForWithNoLookup proves the handler degrades safely when no resolver is wired.
func TestActorForWithNoLookup(t *testing.T) {
	h := NewHandler(nil, nil)

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/logs", nil)

	if got := h.actorFor(c, audit.Entry{UserID: "u-9"}, map[string]string{}); got != "u-9" {
		t.Fatalf("actor = %q, want the raw id", got)
	}
}
