// Package logs serves the global activity log, read from the audit trail. Authorisation
// happens per scope at the route (personal: any member, organization: audit.read, instance:
// audit.read.instance); this package only decides which slice to read.
package logs

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
)

// Scope is which slice of the audit trail a read covers.
type Scope string

const (
	// ScopePersonal is the caller's own entries. It needs no organisation context.
	ScopePersonal Scope = "personal"
	// ScopeOrganization is the caller's current organisation. It needs an org context.
	ScopeOrganization Scope = "organization"
	// ScopeInstance is deployment-level admin activity: rows with no organisation. It
	// needs instance authority and no org context.
	ScopeInstance Scope = "instance"
)

// ErrScopeRequiresOrg is returned when organization scope is asked for with no org context.
var ErrScopeRequiresOrg = errors.New("organization scope needs an organization context")

// Reader is the slice of the audit repository this service needs.
type Reader interface {
	List(ctx context.Context, q audit.Query) ([]audit.Entry, error)
	Facets(ctx context.Context, q audit.Query) (*audit.Facets, error)
	Volume(ctx context.Context, q audit.Query, by audit.VolumeSeriesBy, bucketMS int64) (*audit.Volume, error)
}

// ActivityService reads the global activity log.
type ActivityService struct {
	repo Reader
}

// NewActivityService builds the activity-log service.
func NewActivityService(repo Reader) *ActivityService {
	return &ActivityService{repo: repo}
}

// ListRequest is one page request.
type ListRequest struct {
	StartTime time.Time
	EndTime   time.Time
	OrgID     string
	UserID    string
	Action    string
	Result    string
	Search    string
	Limit     int
	Before    int64
}

// Page is one page of entries plus the cursor for the next.
type Page struct {
	Entries    []audit.Entry
	NextBefore int64
	HasMore    bool
}

const (
	defaultLimit = 50
	maxLimit     = 200
)

// query builds the repository filter for a scope. The scope is what makes the read safe:
// personal filters by actor, organization by org, and instance to deployment-level admin
// actions, and they never combine, so one scope can never widen into another.
func (s *ActivityService) query(scope Scope, req ListRequest) (audit.Query, error) {
	q := audit.Query{
		Action: audit.Action(strings.TrimSpace(req.Action)),
		Result: audit.Result(strings.TrimSpace(req.Result)),
		Search: strings.TrimSpace(req.Search),
		Before: req.Before,
		Limit:  req.Limit,
	}

	switch scope {
	case ScopePersonal:
		if req.UserID == "" {
			return audit.Query{}, errors.New("personal scope needs a caller")
		}
		q.UserID = req.UserID
	case ScopeOrganization:
		if req.OrgID == "" {
			return audit.Query{}, ErrScopeRequiresOrg
		}
		q.OrgID = req.OrgID
	case ScopeInstance:
		q.InstanceOnly = true
	default:
		return audit.Query{}, errors.New("unknown scope")
	}

	return q, nil
}

// List returns one page for the scope.
func (s *ActivityService) List(ctx context.Context, scope Scope, req ListRequest) (*Page, error) {
	q, err := s.query(scope, req)
	if err != nil {
		return nil, err
	}

	if q.Limit <= 0 {
		q.Limit = defaultLimit
	}
	if q.Limit > maxLimit {
		q.Limit = maxLimit
	}
	// One extra row tells us whether another page exists without a second count query.
	q.Limit++

	entries, err := s.repo.List(ctx, q)
	if err != nil {
		return nil, err
	}

	page := &Page{Entries: entries}
	if len(entries) > q.Limit-1 {
		page.HasMore = true
		page.Entries = entries[:q.Limit-1]
		// The oldest returned row is the cursor for the next page.
		page.NextBefore = page.Entries[len(page.Entries)-1].CreatedAt.UnixMilli()
	}

	return page, nil
}

// Facets returns the action and result counts for the same scope and window as List.
func (s *ActivityService) Facets(ctx context.Context, scope Scope, req ListRequest) (*audit.Facets, error) {
	q, err := s.query(scope, req)
	if err != nil {
		return nil, err
	}

	// The rail counts everything in the window, not one page.
	q.Before = 0
	q.Limit = 0
	q.StartTime = req.StartTime
	q.EndTime = req.EndTime

	return s.repo.Facets(ctx, q)
}

// VolumeRequest is one histogram request.
type VolumeRequest struct {
	By string
	ListRequest
	BucketMS int64
}

// ErrUnknownVolumeDimension is returned when the caller names a breakdown that does not exist.
var ErrUnknownVolumeDimension = errors.New("unknown volume dimension")

// Volume returns the activity histogram for the scope and window.
//
// It is computed from the whole window, not from the page the table holds, so the chart
// covers entries that have not been paged in.
func (s *ActivityService) Volume(ctx context.Context, scope Scope, req VolumeRequest) (*audit.Volume, error) {
	q, err := s.query(scope, req.ListRequest)
	if err != nil {
		return nil, err
	}

	// A histogram describes the window, never one page and never a cursor.
	q.Before = 0
	q.Limit = 0
	q.Offset = 0
	q.StartTime = req.StartTime
	q.EndTime = req.EndTime

	by := audit.VolumeSeriesBy(req.By)
	if req.By != "" && !by.IsValid() {
		return nil, ErrUnknownVolumeDimension
	}

	bucketMS := req.BucketMS
	if bucketMS <= 0 {
		bucketMS = chooseBucketMS(req.StartTime, req.EndTime)
	}

	return s.repo.Volume(ctx, q, by, bucketMS)
}

// Volume bucket sizing. A chart is readable at roughly 20-80 buckets.
var volumeBucketSteps = []time.Duration{
	time.Minute,
	5 * time.Minute,
	15 * time.Minute,
	time.Hour,
	6 * time.Hour,
	24 * time.Hour,
	7 * 24 * time.Hour,
}

// targetVolumeBuckets is the ceiling chooseBucketMS aims to stay under.
const targetVolumeBuckets = 60

// chooseBucketMS picks a bucket width that keeps the window under targetVolumeBuckets.
//
// An unbounded window falls back to one minute, matching the repository default.
func chooseBucketMS(from, to time.Time) int64 {
	if from.IsZero() || to.IsZero() || !to.After(from) {
		return int64(time.Minute / time.Millisecond)
	}

	span := to.Sub(from)

	for _, step := range volumeBucketSteps {
		if span/step <= targetVolumeBuckets {
			return int64(step / time.Millisecond)
		}
	}

	return int64(volumeBucketSteps[len(volumeBucketSteps)-1] / time.Millisecond)
}
