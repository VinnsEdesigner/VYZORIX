package search

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/cache"
)

type Result struct {
	Type    string   `json:"type"`
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Snippet string   `json:"snippet,omitempty"`
	OrgID   string   `json:"org_id,omitempty"`
	Status  string   `json:"status,omitempty"`
	Tags    []string `json:"tags,omitempty"`
}

type Service struct {
	db          *sql.DB
	searchCache *cache.Section
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

// SetSearchCache wires a cache section (nil-disabled).
func (s *Service) SetSearchCache(searchCache *cache.Section) {
	s.searchCache = searchCache
}

// key builds a stable cache key from query args.
func (s *Service) key(query, orgID, resourceType string, limit int, tagFilter, sortBy string, allowed map[string]bool) string {
	return fmt.Sprintf("%s|%s|%s|%d|%s|%s|%s", orgID, resourceType, query, limit, tagFilter, sortBy, allowedKey(allowed))
}

// allowedKey sorts the allowed result types so two callers with the same reach
// share a cache entry and two with different reach never do.
func allowedKey(allowed map[string]bool) string {
	types := make([]string, 0, len(allowed))
	for name, ok := range allowed {
		if ok {
			types = append(types, name)
		}
	}
	sort.Strings(types)

	return strings.Join(types, ",")
}

func typeAllowed(allowed map[string]bool, name string) bool {
	return allowed != nil && allowed[name]
}

//nolint:gocyclo
func (s *Service) Search(ctx context.Context, query, orgID, resourceType string, limit int, tagFilter, sortBy string, allowed map[string]bool) ([]Result, error) {
	key := s.key(query, orgID, resourceType, limit, tagFilter, sortBy, allowed)
	if s.searchCache != nil {
		if cached, ok := s.searchCache.Get(key); ok {
			if results, ok := cached.([]Result); ok {
				return results, nil
			}
		}
	}
	results, err := s.searchNow(ctx, query, orgID, resourceType, limit, tagFilter, sortBy, allowed)
	if err != nil {
		return nil, err
	}
	if s.searchCache != nil {
		s.searchCache.Set(key, results)
	}
	return results, nil
}

//nolint:gocyclo,unparam
func (s *Service) searchNow(ctx context.Context, query, orgID, resourceType string, limit int, tagFilter, sortBy string, allowed map[string]bool) ([]Result, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	pattern := "%" + query + "%"

	var devices, members, commands, events, updates []Result
	want := func(name string) bool {
		return resourceType == "" || resourceType == "all" || resourceType == name
	}
	if want("device") && typeAllowed(allowed, "device") {
		devices = s.searchDevices(ctx, orgID, pattern, tagFilter, limit)
	}
	if want("member") && typeAllowed(allowed, "member") {
		members = s.searchMembers(ctx, orgID, pattern, limit)
	}
	if want("command") && typeAllowed(allowed, "command") {
		commands = s.searchCommands(ctx, orgID, pattern, limit)
	}
	if want("event") && typeAllowed(allowed, "event") {
		events = s.searchEvents(ctx, orgID, pattern, limit)
	}
	if want("update") && typeAllowed(allowed, "update") {
		updates = s.searchUpdates(ctx, pattern, limit)
	}

	// Interleave rather than concatenate: with a per-source limit and a shared
	// budget, appending would let devices fill the page and hide every other type.
	results := interleave(devices, members, commands, events, updates)
	if sortBy != "" {
		sortResults(results, sortBy)
	}
	if len(results) > limit {
		results = results[:limit]
	}

	return results, nil
}

// interleave takes one result from each group in turn, dropping the empty ones.
func interleave(groups ...[]Result) []Result {
	out := make([]Result, 0, 32)
	for i := 0; ; i++ {
		added := false
		for _, group := range groups {
			if i < len(group) {
				out = append(out, group[i])
				added = true
			}
		}
		if !added {
			return out
		}
	}
}

func (s *Service) searchDevices(ctx context.Context, orgID, pattern, tagFilter string, limit int) []Result {
	query := `SELECT id, device_name, model, manufacturer, organization_id, online, tags FROM devices WHERE organization_id = ? AND (id LIKE ? OR device_name LIKE ? OR model LIKE ? OR manufacturer LIKE ? OR tags LIKE ?)`
	args := []any{orgID, pattern, pattern, pattern, pattern, pattern}
	if tagFilter != "" {
		query += ` AND tags LIKE ?`
		args = append(args, "%"+tagFilter+"%")
	}
	query += ` LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil
	}
	defer func() { _ = rows.Close() }()

	var results []Result
	for rows.Next() {
		var r Result
		var name, model, manufacturer, tagsJSON sql.NullString
		var online bool
		if err := rows.Scan(&r.ID, &name, &model, &manufacturer, &r.OrgID, &online, &tagsJSON); err != nil {
			continue
		}
		r.Type = "device"
		r.Title = name.String
		if model.String != "" {
			r.Snippet = model.String + " " + manufacturer.String
		}
		if online {
			r.Status = "online"
		} else {
			r.Status = "offline"
		}
		if tagsJSON.Valid {
			_ = json.Unmarshal([]byte(tagsJSON.String), &r.Tags)
		}
		results = append(results, r)
	}
	_ = rows.Err()
	return results
}

// searchMembers matches a member of the calling organisation by name or email.
// organization_members carries the org, so this needs no join through devices.
func (s *Service) searchMembers(ctx context.Context, orgID, pattern string, limit int) []Result {
	rows, err := s.db.QueryContext(ctx,
		`SELECT u.id, u.name, u.email, om.role, om.status
		 FROM organization_members om
		 JOIN users u ON u.id = om.user_id
		 WHERE om.organization_id = ?
		   AND (u.name LIKE ? OR u.email LIKE ? OR om.role LIKE ?)
		 LIMIT ?`,
		orgID, pattern, pattern, pattern, limit)
	if err != nil {
		return nil
	}
	defer func() { _ = rows.Close() }()

	var results []Result
	for rows.Next() {
		var r Result
		var name, email, role, status sql.NullString
		if err := rows.Scan(&r.ID, &name, &email, &role, &status); err != nil {
			continue
		}
		r.Type = "member"
		r.OrgID = orgID
		r.Title = name.String
		if r.Title == "" {
			r.Title = email.String
		}
		r.Snippet = email.String
		r.Status = status.String
		if role.String != "" {
			r.Tags = []string{role.String}
		}
		results = append(results, r)
	}
	_ = rows.Err()
	return results
}

// searchCommands joins devices because commands carry no organisation of their
// own: without the join a member of one organisation could read another's
// command history by searching for a device id.
func (s *Service) searchCommands(ctx context.Context, orgID, pattern string, limit int) []Result {
	rows, err := s.db.QueryContext(ctx,
		`SELECT c.id, c.device_id, c.command, c.status
		 FROM commands c
		 JOIN devices d ON d.id = c.device_id
		 WHERE d.organization_id = ?
		   AND (c.id LIKE ? OR c.command LIKE ? OR c.device_id LIKE ?)
		 LIMIT ?`,
		orgID, pattern, pattern, pattern, limit)
	if err != nil {
		return nil
	}
	defer func() { _ = rows.Close() }()

	var results []Result
	for rows.Next() {
		var r Result
		var deviceID, cmd, status sql.NullString
		if err := rows.Scan(&r.ID, &deviceID, &cmd, &status); err != nil {
			continue
		}
		r.Type = "command"
		r.OrgID = orgID
		r.Title = cmd.String
		r.Snippet = "device: " + deviceID.String
		r.Status = status.String
		results = append(results, r)
	}
	_ = rows.Err()
	return results
}

// searchEvents joins devices for the same reason as searchCommands.
func (s *Service) searchEvents(ctx context.Context, orgID, pattern string, limit int) []Result {
	rows, err := s.db.QueryContext(ctx,
		`SELECT e.id, e.device_id, e.event_type, e.severity
		 FROM device_events e
		 JOIN devices d ON d.id = e.device_id
		 WHERE d.organization_id = ?
		   AND (e.device_id LIKE ? OR e.event_type LIKE ?)
		 LIMIT ?`,
		orgID, pattern, pattern, limit)
	if err != nil {
		return nil
	}
	defer func() { _ = rows.Close() }()

	var results []Result
	for rows.Next() {
		var r Result
		var deviceID, eventType, severity sql.NullString
		if err := rows.Scan(&r.ID, &deviceID, &eventType, &severity); err != nil {
			continue
		}
		r.Type = "event"
		r.OrgID = orgID
		r.Title = eventType.String
		r.Snippet = "device: " + deviceID.String
		r.Status = severity.String
		results = append(results, r)
	}
	_ = rows.Err()
	return results
}

// searchUpdates searches the release catalogue. It is deliberately not
// org-scoped: update_versions has no organisation column because a release is
// an instance-wide artefact, the same APK for every tenant.
func (s *Service) searchUpdates(ctx context.Context, pattern string, limit int) []Result {
	rows, err := s.db.QueryContext(ctx,
		`SELECT version, apk_filename, release_type FROM update_versions WHERE version LIKE ? OR apk_filename LIKE ? LIMIT ?`,
		pattern, pattern, limit)
	if err != nil {
		return nil
	}
	defer func() { _ = rows.Close() }()

	var results []Result
	for rows.Next() {
		var r Result
		var version, filename, releaseType sql.NullString
		if err := rows.Scan(&version, &filename, &releaseType); err != nil {
			continue
		}
		r.Type = "update"
		r.ID = version.String
		r.Title = version.String
		r.Snippet = filename.String + " (" + releaseType.String + ")"
		results = append(results, r)
	}
	_ = rows.Err()
	return results
}

func sortResults(results []Result, sortBy string) {
	switch sortBy {
	case "name":
		sort.Slice(results, func(i, j int) bool {
			return results[i].Title < results[j].Title
		})
	case "type":
		sort.Slice(results, func(i, j int) bool {
			return results[i].Type < results[j].Type
		})
	case "status":
		sort.Slice(results, func(i, j int) bool {
			return results[i].Status < results[j].Status
		})
	}
}
