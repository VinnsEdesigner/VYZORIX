# Permissions Pages — Build Contract

**Status: PROVISIONAL — pins the design while the work is split across sessions.** Delete it
once every section below is implemented and merged; the durable record is the code plus
`AGENTS.md`.

Owner: client UI build plus the server extensions it needs. Last updated: 2026-11-28.

---

## 1. Why

The console already has a **Permissions** nav entry and four page tabs, but the route is an
`EmptyState` placeholder:

```
apps/VyzoriX_web/src/routes/permissions/index.tsx
  <EmptyState message="Permissions is being built." icon="shield" />
```

The server already has the hard part: a scoped permission engine, a four-role ladder, and a
`/v1/me/capabilities` endpoint the client uses to gate every control. What is missing is the
**administration surface**: a page where an admin answers three questions.

1. **Who is in this organisation, and what role do they hold?** (Members)
2. **What does each role actually allow?** (Review)
3. **Who changed access, when, and from what to what?** (Audit)

The page must be **server-authoritative**. The client never derives a role's permissions from a
role name; it renders the server's catalog and gates on `/v1/me/capabilities`. That rule is what
keeps "the button is shown" equivalent to "the server will allow it".

The visual reference is the permissions view in `web/mocks/console/` (`app.js`,
`permissions()` and `mountCharts()`), which already fixes the layout, the role pills, the
capability matrix, and the denied-page state. The mock's data is illustrative; its structure is
the target.

---

## 2. Scope

### Phase 1 — this contract

| Surface | Route | What ships |
|---|---|---|
| Members | `/permissions?tab=members` | Server-scoped member list, search/filter, role change, suspend/reinstate/remove, MFA + last-login visibility, invite action |
| Review | `/permissions?tab=review` | Role capability matrix generated from a server catalog, plus action-set coverage |
| Audit | `/permissions?tab=audit` | Org-scoped access audit with filters, pagination, detail view, CSV export |

The page is reachable only to members holding `members.read` or `audit.read` (in the current
role ladder that means admin and super_admin). Individual tabs and controls are gated
separately.

### Explicit non-goals (Phase 1)

- **No role editor.** The four roles are a fixed ladder (`viewer ⊂ operator ⊂ admin ⊂
  super_admin`). The page grants a role; it does not edit what a role means.
- **No custom per-resource grant editor.** The server stores `resource_permissions`, but the REST
  route guards evaluate wildcard scopes only (`devices:*`, `org:*`, …). A grant narrowed to one
  device would not satisfy `requireScope`, so exposing a per-device editor now would create a
  control the server cannot honour. See §9.
- **No teams/device-group management.** `device_group` has a repository but no HTTP API; team
  grants cannot be authored yet.
- **No invitations tab.** The existing `Invitations` tab is a placeholder and is being removed in
  a follow-up. Do not build it. Invitation *events* still appear in the Audit tab, and the
  Members tab may use the existing invitation endpoint for the pending-invite count and the
  "Invite member" action.
- **No instance/deployment permissions page.** Instance roles (`instance_admin`) are a separate
  grant store; they belong on the deployment/administration surface, not inside an organisation.
- **No GraphQL additions.** REST only.

---

## 3. Current state — what already exists

| Area | Exists | Location | Note |
|---|---|---|---|
| Role ladder | Yes | `internal/domain/organization/organization_entity.go` | `viewer`, `operator`, `admin`, `super_admin`; `Level()` 1–4 |
| Role defaults | Yes | `internal/domain/permission/defaults.go` | Cumulative sets; unknown role falls back to viewer |
| Action catalog | Yes, in code | `internal/domain/permission/{scoped,access,action_sets}.go` | Not exposed over HTTP |
| Effective capabilities | Yes | `GET /v1/me/capabilities`, `internal/api/capabilities_handler.go` | Returns `personal`, `instance`, `org` as `action:scope` strings |
| Client gating | Yes | `hooks/_shared/use-capabilities.ts` | `can(action, scope?)`, `canManageMember(role)` |
| Route enforcement | Yes | `internal/api/route_scope_authz.go` | `requireScope(action, scope)`; fail closed |
| Member list | Yes | `GET /v1/organizations/:id/members` (guard `members.read`) | Active members only; no MFA flag |
| Role change | Yes | `PATCH /v1/organizations/:id/members/:memberId` (guard `members.write`) | Service enforces actor level > target level |
| Suspend / reinstate | Yes | `POST …/suspend`, `POST …/reinstate` | `members.write`; cannot act on self or equal/higher role |
| Remove membership | Yes | `DELETE /v1/organizations/:id/members/:memberId` | `members.delete`; last-super-admin rules in the service |
| Invitations | Yes | `POST /v1/invitations`, `GET /v1/organizations/:id/invitations`, `DELETE /v1/invitations/:id` | Pending count available with `?status=pending` |
| Audit write path | Yes | `internal/audit/` | Buffered logger, redaction, separate-DB option |
| Audit read API | **No** | — | `Repository.List/Count` exist; no HTTP endpoint |
| Audit org scope | **No** | — | `audit_logs` has no `org_id`; an org-scoped read is impossible today |
| Permission catalog API | **No** | — | The mock hardcodes `defaults.go`; a real client must not |
| Custom grant HTTP API | **No** | `internal/domain/permission/grants.go` | Repository only |
| Device groups HTTP API | **No** | `internal/domain/device_group/` | Repository only |
| Page route | Placeholder | `apps/VyzoriX_web/src/routes/permissions/index.tsx` | Tabs already defined in `app-nav.ts` |
| Design reference | Yes | `web/mocks/console/` | Layout, pills, matrix, denied state |

### Defects found while mapping the surface

These are not optional polish; the pages cannot be correct without fixing them.

1. **`GET /organizations/:id/members` hides suspended members.** `MemberStorage.FindByOrganization`
   filters `status = 'active'`, then `MemberService.ListMembersByStatus` filters again in memory.
   A `?status=suspended` request therefore always returns an empty list, and the Members tab
   cannot show a suspended member to reinstate them.
2. **The member list does not carry MFA state.** The mock's "Without MFA" stat and MFA column
   need `users.mfa_enabled`; `OrganizationMember` has no such field.
3. **There is no org-scoped audit read.** `audit_logs` has no `org_id`, so an org admin cannot be
   given an audit view without leaking other organisations' events.
4. **`audit.Repository.List` selects only 10 columns.** It omits `trace_id`, `risk_tier`,
   `actor_type`, `actor_email`, `old_value`, `new_value`; the audit detail view needs them.
5. **`audit.Repository.Count` does not mirror all `List` filters** (it omits resource/IP filters).
   Pagination would disagree with the rows as soon as a filter is added.
6. **Member mutations do not invalidate the members query.** `orval.config.js` invalidates
   `getOrganizations` / `getAuthAdminUsers*` but not the path-keyed `getOrganizationsIdMembers`.
   Orval cannot name a path-keyed query in `mutationInvalidates` (its key function requires the
   id), so the hooks must invalidate by predicate.
7. **Invitation delete has no route guard.** `DELETE /v1/invitations/:id` relies on an in-handler
   check. It is outside the page's write scope but is the same authorization surface; see §10
   follow-ups.

---

## 4. What this needs — the short answer

### Server extensions (must ship first)

1. A **permission catalog** endpoint derived from the same tables the evaluator uses:
   `GET /v1/organizations/:id/permissions/catalog`.
2. An **org-scoped access audit** read path:
   `GET /v1/organizations/:id/audit` and `GET /v1/organizations/:id/audit/export`.
3. `audit_logs.org_id` plus the matching `audit.Entry` / `Query` / separate-DB changes.
4. Access-change **audit events** written by the application services so both REST and GraphQL
   are covered: role changes, suspension, reinstatement, removal, ownership transfer, invitation
   create/cancel/accept/reject.
5. **Member DTO** gains `mfa_enabled`; the member query returns suspended members and
   `ListMembersByStatus` works for `active`, `suspended`, and empty (all non-removed).
6. Handler wiring for the three new routes (they can live on `*Server`, like
   `capabilitiesHandler`), OpenAPI DTOs, codegen, and tests.
7. No new database table and no new authorization action. The catalog is guarded by
   `members.read`; the audit is guarded by `audit.read`. Both already exist and are admin-only.

### Client targets

1. A tab-aware `/permissions` route with a capability gate and per-tab gates.
2. Members tab: the member table, filters, role dialog, membership lifecycle actions, MFA/last
   login, invite action, and the four summary stats.
3. Review tab: the role × action matrix and action-set coverage, rendered entirely from the
   server catalog.
4. Audit tab: filters, table, detail drawer, pagination, CSV export.
5. A domain module, hooks, MSW handlers, i18n keys, and tests.
6. Nav gating: hide the Permissions item when the caller holds neither `members.read` nor
   `audit.read` (after capabilities settle). Keep the page gate authoritative; never rely on nav
   hiding for security.

### Blocked / deferred (do not start in Phase 1)

- Custom grant CRUD, teams/device groups, instance permissions, the invitations tab, and any
  per-resource scope picker.

---

## 5. Vocabulary and invariants

| Term | Meaning | Wire form |
|---|---|---|
| Action | A resource-scoped operation | `device.read`, `members.write`, `shell.execute` |
| Scope | A hierarchical resource path, optional trailing `:*` | `devices:*`, `org:*`, `devices:<device-id>` |
| Capability | `action:scope` | `members.read:org:*` |
| Action set | An aggregate that expands into base actions | `device.manage` → device read/write/delete/assign |
| Role default | The cumulative scopes a role grants | `DefaultScopesForRole(role)` |
| Instance role | Authority over the deployment | `none`, `instance_admin` |
| Subject | Who a persisted grant is for | `operator` (user), `team` (device group), `builtin` |

**Invariants**

- The server is the only place that maps a role to capabilities. The client renders the catalog
  and asks `/v1/me/capabilities`; it never turns a role string into a permission.
- Capability strings are `action:scope` and **both parts can contain colons**. Split on the
  FIRST colon (already handled in `use-capabilities.ts`).
- Scope matching is fail-closed: a grant must equal the target or cover it with a trailing `:*`.
  Wildcards anywhere else are invalid.
- An unknown role falls back to the viewer set; an unknown action requires admin. Do not weaken
  either default.
- Instance and personal actions are **not** org permissions. The Review matrix lists only
  org-scoped actions; `admin.lockout`, `admin.impersonate`, `admin.users`, `org.list`,
  `org.create`, `account.*`, and `invitation.read` are excluded.

---

## 6. Server contract

### 6.1 Permission catalog

```
GET /v1/organizations/:id/permissions/catalog
Guard: requireScope(members.read, org:*)
Auth:  session cookie (or API key with an equivalent membership)
```

Response `200`:

```json
{
  "roles": ["viewer", "operator", "admin", "super_admin"],
  "actions": [
    { "action": "device.read", "scope": "devices", "access": "read" },
    { "action": "members.write", "scope": "org", "access": "write" }
  ],
  "action_sets": [
    {
      "action": "device.manage",
      "members": ["device.read", "device.write", "device.delete", "device.assign"],
      "roles": ["admin", "super_admin"]
    }
  ],
  "role_defaults": [
    {
      "role": "viewer",
      "grants": [
        { "action": "device.read", "scope": "devices:*" },
        { "action": "settings.read", "scope": "org:*" }
      ]
    }
  ],
  "audit_actions": [
    "invitation_accepted",
    "invitation_created",
    "invitation_rejected",
    "invitation_revoked",
    "member_ownership_transferred",
    "member_reinstated",
    "member_removed",
    "member_role_changed",
    "member_suspended"
  ]
}
```

Rules:

- `roles` is the fixed ladder in order `viewer`, `operator`, `admin`, `super_admin`.
- `actions` contains every **base org-scoped action** exactly once, sorted by action name.
  `scope` is `permission.RequiredScope(action)` (the prefix; the wildcard grant is `<prefix>:*`).
  `access` is `permission.RequiredAccess(action).String()` and is display metadata only.
- `action_sets` contains every aggregate in `permission.actionSets`, sorted by action. `members`
  is the expansion; `roles` is the set of roles whose defaults cover **every** member action at
  that action's own wildcard scope. The server computes `roles`; the client must not.
- `role_defaults` is `permission.DefaultScopesForRole(role)` for each role, in that order. A grant
  is `{action, scope}`, not a parsed string.
- `audit_actions` is `audit.AccessActions()` (see §6.4). It is the audit tab's filter list.
- No human labels in the payload. Labels are i18n keys (`permissions.action.<action>`,
  `permissions.scope.<scope>`, `permissions.audit.action.<event>`); an unknown key falls back to
  the raw machine string.
- No secrets. The catalog is static policy, not user data.

Implementation:

- New `internal/domain/permission/catalog.go`:
  - `AllActions() []Action` — explicit, sorted list of base org actions. A test asserts it equals
    the keys of `actionScope` (which is the org-scoped set) and that every one has an
    `actionAccess` entry.
  - `RoleLadder() []string`, `AllActionSets() []ActionSetInfo`,
    `RoleDefaultGrants(role) []ScopedPermission`, `BuildCatalog() Catalog`.
  - `ActionSetInfo{Action, Members, Roles}`.
- New `internal/api/permission_catalog_handler.go` — a `*Server` method, like
  `capabilitiesHandler`. It resolves `orgID := middleware.GetOrganizationID(c)` and rejects a
  path `:id` that differs (defence in depth, 403). It maps the domain catalog to the OpenAPI DTOs.
- No new handler dependency, no `wire.go` change. The route records its guard through
  `s.requireScope`, so `route_contract_test.go` includes it automatically.

Tests:

- `permission/catalog_test.go`: every action has access and scope; `AllActions` has no extras or
  omissions; every role default grant references a catalog action and a wildcard scope; every
  action-set member is a catalog action; every action set's `roles` matches an independent
  evaluator check.
- Handler test: shape, role order, action-set coverage, 403 for a mismatched `:id`, 403 for an
  operator (guard), 200 for an admin.

### 6.2 Member list changes

`OrganizationMember` (OpenAPI + domain) gains:

```go
MFAEnabled bool `json:"mfa_enabled"`
```

`MemberStorage` joins `COALESCE(u.mfa_enabled, 0)` alongside the existing user columns and
populates the field for every member read. The wire field is `mfa_enabled`.

Status filtering:

- Add `FindAllByOrganization(ctx, orgID)` to `organization.MemberRepository` and
  `MemberStorage`. It returns every membership whose status is not `removed`, ordered by
  `joined_at`.
- `MemberService.ListMembersByStatus` uses it. An empty status returns active + suspended; a
  status returns exactly that lifecycle. `removed` is never returned.
- Keep `FindByOrganization` (active only) for existing callers (`UserStats`,
  organisation deletion/session revocation). Do not silently change their counts.
- `GET /v1/organizations/:id/members?status=suspended` must now return suspended members. Add a
  storage test with one active, one suspended, one removed row.

The wire field `last_seen` is populated from `users.last_login_at` (not a live session
heartbeat). The UI labels it **Last login** and the contract keeps the field name to avoid a
breaking rename. A future cleanup may add `last_login_at` and deprecate `last_seen`.

### 6.3 Access audit — read API

```
GET /v1/organizations/:id/audit
Guard: requireScope(audit.read, org:*)
Query: page (default 1), limit (default 50, max 200),
       action (one of catalog.audit_actions), actor_id, result,
       from, to (epoch millis, inclusive), q (actor_email or resource_id)

200:
{
  "entries": [
    {
      "id": "…",
      "created_at": 1764364800000,
      "actor_id": "user-id",
      "actor_email": "admin@acme.io",
      "actor_type": "user",
      "action": "member_role_changed",
      "resource_type": "member",
      "resource_id": "member-id",
      "result": "success",
      "ip_address": "203.0.113.7",
      "old_value": "{\"role\":\"operator\"}",
      "new_value": "{\"role\":\"admin\"}",
      "metadata": { "target_user_id": "…", "target_email": "sam@acme.io" }
    }
  ],
  "total": 42,
  "page": 1,
  "limit": 50,
  "total_pages": 1
}
```

Rules:

- Always filter `org_id = :id` in SQL. Never load a row and then check the org in Go.
- Rows with `org_id IS NULL` are **never** returned. Pre-migration audit entries cannot be
  attributed to an organisation, so showing them to an org admin would be a cross-tenant leak.
  State this in the handler comment and the tests.
- If both `from` and `to` are absent, default to the last 30 days. Reject `from > to`.
- `action` is validated against `audit.AccessActions()`; unknown → 400. This is an access audit,
  not a general log browser.
- `result` is one of `success | failure | blocked | pending`; empty means all.
- `q` matches `actor_email` or `resource_id` with an escaped `LIKE` (`%`, `_`, `\` escaped).
- `limit` is clamped to 200; `page` is clamped to ≥1. `total_pages` is `ceil(total/limit)`.
- The handler returns `503` with a structured error when no audit store is configured (nil
  logger), not an empty list that looks like "no events".

Export:

```
GET /v1/organizations/:id/audit/export
Guard: requireScope(audit.read, org:*)
Same filters; page/limit ignored.
200 text/csv; charset=utf-8
Content-Disposition: attachment; filename="vyzorix-access-audit-<org>-<yyyy-mm-dd>.csv"
```

- Maximum 10,000 rows. If the filtered set is larger, return `400` with "narrow the date range"
  rather than silently truncating.
- Columns: `when, actor_email, actor_id, actor_type, action, resource_type, resource_id, result,
  ip_address, old_value, new_value, metadata_json`.
- **CSV formula-injection guard:** prefix any cell beginning with `=`, `+`, `-`, or `@` with a
  single quote. Audit metadata is free text; a spreadsheet must not execute it.
- Export uses the same query builder as the list, so a filter cannot mean two different things.

Implementation:

- New `internal/api/access_audit_handler.go` with `accessAuditHandler` and
  `accessAuditExportHandler` as `*Server` methods. They use `s.AuditLogger`, which the `Server`
  already holds. No new handler dependency.
- `audit.Logger` gains `List(ctx, Query)` and `Count(ctx, Query)` delegating to the primary
  repository (the primary store is always written, even when the separate DB is enabled).
- `audit.Repository.List` selects and scans **every** column: `id, org_id, user_id, action,
  resource_type, resource_id, ip_address, user_agent, metadata, result, created_at, trace_id,
  risk_tier, actor_type, actor_email, old_value, new_value`.
- `List` and `Count` share one `whereClause(q)` helper (args included) so filters cannot drift.
  Add `OrgID`, `ResourceType`, `ResourceID`, `IPAddress`, and `Search` to `Query`.
- `Count` mirrors every `List` filter, not just user/action/result/time.
- `metadata` is decoded into `map[string]string`; malformed JSON yields an empty map, never a 500.

### 6.4 Access audit — persistence and events

**Schema.** Migration `104_audit_org_scope.go`:

```sql
ALTER TABLE audit_logs ADD COLUMN org_id TEXT;
CREATE INDEX IF NOT EXISTS idx_audit_org_created ON audit_logs(org_id, created_at DESC);
```

- Register `Version: 104`, `Name: "audit_org_scope"` in `sqlite.go`. The current highest is 103.
  Never reuse a version: the runner skips `version <= currentVersion`, and a dev DB that already
  recorded a number will silently skip a reused one.
- `audit.Entry` gains `OrgID string`; `Repository.Log` writes it.
- `SeparateDBRepository.createAuditSchema` adds `org_id` to the `CREATE TABLE`; an idempotent
  `ensureColumn` (PRAGMA `table_info` + `ALTER TABLE`) adds it to existing separate DB files.
  Add `idx_audit_org_created` there too.

**Request metadata.** Services write events so REST and GraphQL are both covered. IP/UA/trace
come from a context carrier:

- `audit.RequestMeta{IPAddress, UserAgent, TraceID}` with
  `WithRequestMeta(ctx, meta)` / `RequestMetaFrom(ctx)`.
- `middleware.AuditContext()` is registered in `setupGlobalMiddleware` immediately after
  `Tracing()`. It stores `c.ClientIP()`, `User-Agent`, and `middleware.GetTraceID(c)` on
  `c.Request.Context()`.
- `audit.Logger.Access(ctx, AccessEvent)` fills `IPAddress`, `UserAgent`, `TraceID` from the
  context; the event supplies org/actor/action/target/result/old/new/metadata.
- `NoOpLogger.Access` is a no-op. Services hold `*audit.Logger` (nil-checked) or a small
  interface; `MemberService.SetAuditLogger` and `InvitationService.SetAuditLogger` are setters so
  existing constructor call sites and tests do not churn. Wire the setter in
  `wire/providers.go` / `api_server.go` after the logger exists.

**Event actions.** Add to `internal/audit/audit_repository.go`:

```
member_role_changed
member_suspended
member_reinstated
member_removed
member_ownership_transferred
invitation_created
invitation_revoked
invitation_accepted
invitation_rejected
```

`audit.AccessActions() []string` returns them sorted. The catalog handler includes that list.

**Write points** (application services, after the mutation succeeds and after the transaction
commits):

| Where | Action | `old_value` → `new_value` | Metadata |
|---|---|---|---|
| `MemberService.UpdateMemberRole` | `member_role_changed` | `{"role":"operator"}` → `{"role":"admin"}` | target user id/name; `TargetEmail` |
| `MemberService.SuspendMember` | `member_suspended` | `{"status":"active"}` → `{"status":"suspended"}` | target user id/name; `TargetEmail` |
| `MemberService.ReinstateMember` | `member_reinstated` | `{"status":"suspended"}` → `{"status":"active"}` | target user id/name; `TargetEmail` |
| `MemberService.RemoveMember` | `member_removed` | `{"status":"active\|suspended"}` → `{"status":"removed"}` | target user id/name; `TargetEmail` |
| `MemberService.TransferOwnership` | `member_ownership_transferred` | `{"owner_user_id":"…"}` → `{"owner_user_id":"…"}` | target member id; `TargetEmail` |
| `InvitationService.CreateInvitation` | `invitation_created` | absent → `{"status":"pending"}` | invitation id, role; `TargetEmail` |
| `InvitationService.CancelInvitation` | `invitation_revoked` | `{"status":"pending"}` → `{"status":"cancelled"}` | invitation id, email |
| `InvitationService.AcceptInvitation` | `invitation_accepted` | `{"status":"pending"}` → `{"status":"accepted"}` | invitation id, email, member id |
| `InvitationService.RejectInvitation` | `invitation_rejected` | `{"status":"pending"}` → `{"status":"rejected"}` | invitation id, email |

- `Result` is `success` for these. Denied attempts are not part of the Phase 1 access audit; add
  `blocked` events in a follow-up if the denial paths are to be audited.
- Actor id and email come from the actor membership the service already loads for its
  authorization check (`actorMember.UserEmail`). The invitee is the actor for accept/reject; the
  inviter is the actor for create/cancel.
- `CancelInvitation` gains `(orgID, actorID, actorEmail)` parameters so it can audit; both call
  sites (REST handler and GraphQL resolver) pass values they already have. Accept/reject keep
  their signatures: the service captures the invitation inside the transaction and audits after
  commit.
- Old/new values are JSON strings. They are passed through the existing redactor; never put a
  token, key, or password in them.
- Audit is best-effort: a failed audit write must not fail the access change. The logger already
  logs write errors.

**Tests.**

- `audit/audit_repository_org_test.go`: two orgs' rows are isolated; a NULL-org row never
  appears in an org query; `Count` agrees with `List` for every filter combination used.
- `audit/separate_store_test.go`: the separate schema has `org_id`; an existing file is upgraded
  idempotently.
- Service tests with a real SQLite store: each access mutation writes the expected action,
  org, actor, target, and old/new values; a denied mutation writes none.
- Handler tests: filters, pagination, unknown action → 400, mismatched `:id` → 403, nil logger →
  503, CSV header + formula-injection escaping + row cap.

### 6.5 Routes and guards

Register inside `setupOrganizationRoutes`, on the existing `orgScoped` group (organisation
context + membership middleware are already applied):

```go
orgScoped.GET("/:id/permissions/catalog",
    s.requireScope(permission.ActionMembersRead, permission.WildcardScope(permission.ScopeOrg)),
    s.permissionCatalogHandler)

orgScoped.GET("/:id/audit",
    s.requireScope(permission.ActionAuditRead, permission.WildcardScope(permission.ScopeOrg)),
    s.accessAuditHandler)

orgScoped.GET("/:id/audit/export",
    s.requireScope(permission.ActionAuditRead, permission.WildcardScope(permission.ScopeOrg)),
    s.accessAuditExportHandler)
```

- No new action constants. `members.read` and `audit.read` already exist, are admin-only, and are
  reachable by a role default, so the route contract test passes without changes.
- The handlers resolve the org from the middleware and compare it with `:id`; a mismatch is 403,
  not a query with a caller-supplied tenant id.
- The catalog/audit routes must not be registered on the instance or public groups.

### 6.6 OpenAPI and codegen

Add to `apps/api/openapi/schemas.go`:

```go
type PermissionActionInfo struct {
    Action string `json:"action"`
    Scope  string `json:"scope"`
    Access string `json:"access"`
}

type PermissionActionSetInfo struct {
    Action  string   `json:"action"`
    Members []string `json:"members"`
    Roles   []string `json:"roles"`
}

type PermissionGrantInfo struct {
    Action string `json:"action"`
    Scope  string `json:"scope"`
}

type PermissionRoleDefaults struct {
    Role   string                `json:"role"`
    Grants []PermissionGrantInfo `json:"grants"`
}

type PermissionCatalogResult struct {
    Roles         []string                  `json:"roles"`
    Actions       []PermissionActionInfo    `json:"actions"`
    ActionSets    []PermissionActionSetInfo `json:"action_sets"`
    RoleDefaults  []PermissionRoleDefaults  `json:"role_defaults"`
    AuditActions  []string                  `json:"audit_actions"`
}

type AccessAuditEntry struct {
    ID           string            `json:"id"`
    CreatedAt    int64             `json:"created_at"`
    ActorID      string            `json:"actor_id,omitempty"`
    ActorEmail   string            `json:"actor_email,omitempty"`
    ActorType    string            `json:"actor_type,omitempty"`
    Action       string            `json:"action"`
    ResourceType string            `json:"resource_type,omitempty"`
    ResourceID   string            `json:"resource_id,omitempty"`
    TargetEmail  string            `json:"target_email,omitempty"`
    Result       string            `json:"result"`
    IPAddress    string            `json:"ip_address,omitempty"`
    OldValue     string            `json:"old_value,omitempty"`
    NewValue     string            `json:"new_value,omitempty"`
    Metadata     map[string]string `json:"metadata,omitempty"`
}

type AccessAuditListResult struct {
    Entries    []AccessAuditEntry `json:"entries"`
    Total      int                `json:"total"`
    Page       int                `json:"page"`
    Limit      int                `json:"limit"`
    TotalPages int                `json:"total_pages"`
}
```

Annotate the handlers with `@Tags permissions` and the `@Router` paths above. Regenerate in the
documented order (no `pnpm` on PATH here):

1. `cd apps/api && swag init -g cmd/api/api_main.go --parseDependency --output ./swag`
2. `python3 tooling/codegen/build_openapi3.py`
3. `python3 tooling/codegen/build_zod.py`
4. `./node_modules/.bin/orval --config orval.config.js` — **both** projects
5. `python3 tooling/codegen/organize_query_hooks.py` (mandatory; without it `tsc` fails in
   unrelated tags)
6. `python3 tooling/codegen/build_selectors.py`
7. `python3 tooling/codegen/check_mutation_invalidation.py`

The generated hooks land in `apps/VyzoriX_web/src/generated-rq/permissions/permissions.ts`
(tag `permissions`); the SDK lands in `packages/API_Client/src/generated/permissions/`.

---

## 7. Client contract

### 7.1 Route and gates

- `apps/VyzoriX_web/src/routes/permissions/index.tsx` becomes tab-aware, mirroring
  `routes/profile/index.tsx`:
  - `validateSearch` accepts `tab`.
  - Tabs: `members` (default), `review`, `audit`.
  - `invitations` is accepted only long enough to render a deprecation notice; it is removed
    from `pageTabs` and `appNav` in the follow-up that deletes the tab. Do not build an
    invitations panel.
- `app-nav.ts` already defines the tab list; remove `invitations` in the follow-up.
- Page metadata:

| Tab | Title | Subtitle |
|---|---|---|
| members | Permissions | Who is in this organisation and what role they hold |
| review | Permissions | What each role can do |
| audit | Permissions | Every access change, who made it, and when |

- **Route gate:** `CapabilityGate` with `anyOf={['members.read', 'audit.read']}`. If the
  capabilities query is still loading, show a spinner (not a denial). If it failed, show a retry
  state. If denied, render the mock's denied panel: lock icon, "You don't have access to this
  page", the required capability strings, the caller's role, and "Back to home".
- **Tab gates:** Members and Review require `members.read`; Audit requires `audit.read`. Render
  only the tabs the caller can open (all three for an admin today).
- **Nav gate:** `NavItem` gains `requires?: string[]`. `AppShell` filters items with
  `capabilities.canAny(requires)` once `isLoading` is false. `Permissions` requires
  `['members.read', 'audit.read']`. Hiding is UX only; the page gate and the server guard are
  authoritative.
- **Control gates:** when a caller can open a page but not perform an action, render the control
  **disabled with a reason** (the mock's `canDo` behaviour), not hidden.

Add `canAny(actions: string[], scope?: string): boolean` to `useCapabilities` (a thin `some`
over `can`), with unit tests.

### 7.2 Members tab

Header:

- Title/subtitle from §7.1.
- Actions: **Invite member** (`members.write`). Reuse the existing invitation mutation and
  dialog pattern from `admin-users-page.tsx`; extracting that dialog into
  `ui/components/shared/invite-member-modal.tsx` is preferred over duplicating it.

Summary stats (four panels, mock layout):

| Stat | Source |
|---|---|
| Active members | count of members with `status === 'active'` |
| Admins | count of `admin` + `super_admin` |
| Pending invites | `GET /organizations/:id/invitations?status=pending` length |
| Without MFA | active members with `mfa_enabled === false` |

Filters:

- Search by name or email, debounced 300 ms (`useDebounce`).
- Role segmented control: All, viewer, operator, admin, super_admin.
- Status segmented control: All, active, suspended.
- A result count ("N of M members").

Table columns:

1. Member — avatar (`UserAvatar`), name, email.
2. Role — neutral pill with a semantic dot (viewer off, operator warn, admin/super_admin ok).
3. Status — neutral pill with a dot (active ok, suspended warn).
4. MFA — On/Off (neutral pill or text; no colour fill).
5. Last login — `last_seen` from the API (label it "Last login"), preference-formatted.
6. Actions — row menu.

Row actions:

- **Change role** — opens `ChangeRoleDialog`.
  - Options are roles strictly below the actor's role, never `super_admin`:
    super_admin → admin/operator/viewer; admin → operator/viewer.
  - Disabled for self, for targets at or above the actor's level
    (`canManageMember(targetRole)` plus a self check), and for `super_admin` targets.
  - Mutation: `useUpdateMemberRole` (`PATCH /organizations/:id/members/:memberId`).
  - Confirm button labelled "Change role"; success toast "Role updated"; failure toast with the
    server message.
- **Suspend** / **Reinstate** — `members.write`, confirmation dialog, existing hooks.
- **Remove** — `members.delete`, destructive confirmation naming the member. The service blocks
  removing the last super_admin; surface the error.
- **Transfer ownership** — super_admin only, optional in Phase 1. If shipped, it uses the
  existing `POST …/members/:memberId/transfer` and a destructive confirmation. Do not add a
  second path to super_admin; role change must still refuse `super_admin`.

Data:

- `useOrganizationMembers(orgId)` with **no status filter** (all non-removed) and a second query
  per selected status if you prefer server filtering. The page needs the full set for the stats.
- Server returns `mfa_enabled`; the fixture must carry it.
- Invalidation: after role/suspend/reinstate/remove/invite, invalidate the org members query and
  the org invitations query **by predicate** (path-keyed generated queries cannot be named in
  `orval.config.js`). Centralize this in `useInvalidatePermissions()` so every mutation calls the
  same predicate. Existing `getAuthAdminUsers*` invalidation stays.
- Do not optimistically mutate; wait for the server and refetch.

States:

- Loading: skeleton rows (or `LoadingPlaceholder`) inside the table.
- Empty: "No members match these filters" with a Clear filters action.
- Error: inline error with Retry, not a toast only.
- Denied controls: disabled with a tooltip naming the missing capability.

### 7.3 Review tab

Layout:

- A single panel titled "Role capabilities", subtitle "What each role can do — permissions are
  derived from the role."
- Columns: Capability, then viewer, operator, admin, super_admin (server `roles` order).
- Rows grouped by `scope` (Devices, Organisation, Telemetry, Diagnostics, Updates, Inbox) with a
  group header; within a group, sorted by action.
- Each row shows the i18n label (fallback: the action string) and the machine key in a mono
  caption. Cells show a check (granted) or a dot (not granted) with an accessible name
  (`aria-label="device.read granted to admin"` / `not granted`).
- The data comes from `role_defaults`: build a set of `action:scope` per role and match the row's
  action at its wildcard scope. Do not encode role→action rules in the client.
- A second panel, "Action sets", lists each aggregate, its member actions, and the roles whose
  defaults cover all members (server-provided `roles`). This is the summary an admin uses before
  granting a role.
- A legend: "Role defaults are cumulative. A higher role includes everything below it. Custom
  per-resource grants are managed separately and are not editable here."

States: loading skeleton, error with retry, empty catalog (should not happen; show "No
capabilities reported by the server").

No controls other than a Refresh action.

### 7.4 Audit tab

Filters:

- Range: last 24 hours, 7 days, 30 days (default), All.
- Action: All + the server `audit_actions` list.
- Result: All, success, failure, blocked, pending.
- Actor: debounced search (email or user id) mapped to `q`.
- Apply is immediate on change; Reset restores 30 days + All. Any filter change resets `page` to 1.

Table columns:

1. When — preference-formatted timestamp.
2. Actor — `actor_email || actor_id || "system"`.
3. Action — i18n label, fallback to the raw action.
4. Target — `metadata.target_email || metadata.email || resource_id`.
5. Detail — old → new summary (parse the JSON strings; on parse failure show the raw text).
6. Result — neutral pill with a dot (success ok, failure err, blocked warn, pending off).

Row click opens `AuditDetailDrawer`:

- All fields, including `actor_type`, `ip_address`, `resource_id`, `resource_type`, and metadata
  as a definition list.
- JSON values rendered as preformatted text; never injected as HTML.
- Copy buttons for IDs are optional.

Pagination:

- Server-driven: `page`, `limit` (50), `total`, `total_pages`.
- Keep previous data while the next page loads (`keepPreviousData`/`placeholderData`) so the
  table does not blank.

Export:

- Button "Export CSV" gated by `audit.read` (the whole tab is already gated).
- Calls `GET /organizations/:id/audit/export` with the current filters and
  `responseType: 'blob'`; downloads the server-produced file. Do not build the CSV client-side
  from the current page.
- Disabled while exporting; failure shows a toast with the structured error (e.g. "narrow the
  date range").

States:

- Loading, empty ("No access events in this range"), error with retry, 503 ("Audit store is not
  configured").

### 7.5 Domain layer

New `packages/API_Client/src/domain/permissions/`:

- `permissions-vocabulary.ts`:
  - `PERMISSION_ROLES = ['viewer','operator','admin','super_admin'] as const`
  - `PERMISSION_ACTIONS = [...] as const` — every base org action, for label coverage and stable
    ordering.
  - `ACTION_SETS = [...] as const`
  - `ACCESS_AUDIT_ACTIONS = [...] as const`
  - `ROLE_LABEL_KEYS`, `AUDIT_ACTION_LABEL_KEYS` helpers that build the i18n keys.
  - No role→action defaults. The server sends those.
- `permissions-mappers.ts`:
  - `mapPermissionCatalog(wire)` → camelCase, `createdAt` not applicable, grants preserved as
    `{action, scope}`.
  - `mapAccessAuditEntry(wire)` → `createdAt: Date`, `oldValue`/`newValue` parsed into
    `unknown | null` with a raw fallback, `metadata` default `{}`.
  - Unknown action/scope/role strings are preserved and rendered raw; never throw.
- `permissions-validators.ts`:
  - `scopeWildcard(prefix)`, `scopeMatches(grant, target)` (mirror of the server's trailing-`*`
    rule, for display filtering only).
  - `canManageRole(actorRole, targetRole)` and `isSelf(userId, memberUserId)` for disabling
    controls (the server remains authoritative).
- `index.ts` re-exports; add `export * from './permissions';` to
  `packages/API_Client/src/domain/index.ts`.

### 7.6 Hooks

New `apps/VyzoriX_web/src/hooks/permissions/use-permissions.ts`:

- `usePermissionCatalog(orgId)` — generated `useGetOrganizationsIdPermissionsCatalog`, enabled
  when `orgId` is set, `staleTime` 5 minutes (static policy).
- `useAccessAudit(orgId, params)` — generated `useGetOrganizationsIdAudit`, keeps previous data,
  placeholder while loading.
- `useExportAccessAudit()` — generated export function with `responseType: 'blob'`, or a thin
  wrapper that builds the download URL; returns a mutation-like `{ exportAudit, isExporting }`.
- `useInvalidatePermissions()` — `useQueryClient` + predicate:
  - invalidate keys whose URL contains `/organizations/` and `/members` (members list),
  - invalidate keys containing `/organizations/` and `/invitations` (pending count),
  - invalidate `/organizations/:id/permissions/catalog` and `/organizations/:id/audit` only if a
    future mutation can change them (today they are read-only; harmless to include).
  - The predicate must not invalidate the `getMeCapabilities` query by accident.
- Members tab hooks may live in `hooks/organization/use-members.ts`; add the predicate
  invalidation there via `onSuccess` in the wrapper hooks:
  `useSuspendMember`, `useReinstateMember`, `useRemoveMember`, `useUpdateMemberRole`,
  `useInviteMember`.
- No direct `fetch` calls in components; all HTTP goes through generated SDK/hooks, except the
  export blob call which uses the generated function with `responseType: 'blob'`.

Add `apps/VyzoriX_web/src/hooks/permissions/index.ts` and export from `hooks/index.ts` if that
barrel exists.

### 7.7 Components and files

New:

```
apps/VyzoriX_web/src/routes/permissions/index.tsx                 (tab-aware route)
apps/VyzoriX_web/src/ui/pages/permissions/permissions-page.tsx    (gate + tab switch)
apps/VyzoriX_web/src/ui/pages/permissions/members-tab.tsx
apps/VyzoriX_web/src/ui/pages/permissions/change-role-dialog.tsx
apps/VyzoriX_web/src/ui/pages/permissions/review-tab.tsx
apps/VyzoriX_web/src/ui/pages/permissions/audit-tab.tsx
apps/VyzoriX_web/src/ui/pages/permissions/audit-detail-drawer.tsx
apps/VyzoriX_web/src/ui/pages/permissions/role-badge.tsx
apps/VyzoriX_web/src/ui/components/shared/capability-gate.tsx
apps/VyzoriX_web/src/ui/components/shared/invite-member-modal.tsx  (extracted)
apps/VyzoriX_web/src/hooks/permissions/use-permissions.ts
apps/VyzoriX_web/src/hooks/permissions/index.ts
```

Changed:

```
apps/VyzoriX_web/src/ui/components/layout/nav-model.ts    (requires?: string[])
apps/VyzoriX_web/src/ui/components/layout/app-nav.ts      (Permissions requires; invitations removed later)
apps/VyzoriX_web/src/ui/components/layout/app-shell.tsx   (filter by capability after load)
apps/VyzoriX_web/src/hooks/_shared/use-capabilities.ts    (canAny)
apps/VyzoriX_web/src/hooks/organization/use-members.ts    (predicate invalidation, status handling)
apps/VyzoriX_web/src/lib/i18n/locales/en/vyzor-common-en.ts
apps/VyzoriX_web/src/lib/i18n/locales/fr/vyzor-common-fr.ts
apps/VyzoriX_web/src/test/msw/vyzor-msw-handlers-index.ts
apps/VyzoriX_web/src/test/msw/vyzor-msw-handlers-permissions.ts (new)
```

Style rules:

- Emotion `css` + `useStyles2` with theme tokens; no raw hex values.
- 8px spacing grid; neutral pills; semantic dot for role/status/result; rose accent only for the
  primary action.
- Tables use `filterTableStyles`/`Table` patterns from `ui/components/shared/table`.
- Every control has an accessible name; dialogs trap focus and restore it; Escape closes.
- Dates and bytes use `usePreferencesFormat()` where applicable; audit timestamps must respect
  the user's time format.

### 7.8 i18n

Add keys to both `vyzor-common-en.ts` and `vyzor-common-fr.ts` with **identical key sets** (the
existing `i18n-language.test.tsx` asserts this):

```
permissions.title, permissions.subtitle.*
permissions.tab.members|review|audit
permissions.stat.active|admins|pendingInvites|withoutMfa
permissions.filter.search|role|status|all
permissions.table.member|role|status|mfa|lastLogin|actions
permissions.action.changeRole|suspend|reinstate|remove|transfer|invite
permissions.role.<role>
permissions.status.<status>
permissions.mfa.on|off
permissions.review.title|subtitle|legend|actionSets|capability|granted|notGranted|refresh
permissions.action.<action>            (one per PERMISSION_ACTIONS entry)
permissions.scope.<scope>
permissions.audit.title|subtitle|range|action|result|actor|target|detail|when|export|empty|error
permissions.audit.action.<event>       (one per ACCESS_AUDIT_ACTIONS entry)
permissions.denied.title|body|back
```

Use `useVyzorTranslation()`; remember the default namespace is `common`, so keys are looked up
without a `common.` prefix.

### 7.9 Client tests

- `src/test/domain/permissions-mappers.test.ts`: catalog mapping, audit Date parsing, malformed
  old/new JSON fallback, unknown action/scope preservation.
- `src/test/hooks/use-permissions.test.ts`: catalog/audit fetch, org switching changes the key,
  error state, export blob call.
- `src/test/hooks/use-capabilities.test.ts`: add `canAny` cases.
- `src/test/components/permissions-route.test.tsx`: denied gate (no capabilities), spinner while
  loading, tab switching, invitations tab shows the deprecation notice.
- `src/test/components/permissions-members.test.tsx`: stats, search/role/status filters,
  suspended row visible, role dialog options filtered by actor role, self row disabled, action
  calls the right hook and invalidates.
- `src/test/components/permissions-review.test.tsx`: matrix cells come from fixture defaults,
  action-set coverage, unknown action falls back to the raw key.
- `src/test/components/permissions-audit.test.tsx`: filters map to query params, pagination,
  empty/error/503 states, export button calls the export hook, detail drawer renders
  old/new/metadata as text.
- `src/test/msw/vyzor-msw-handlers-permissions.ts` + fixtures: catalog, member list (active +
  suspended, MFA on/off), audit pages, export.
- Accessibility assertions: role/column headers, dialog labels, disabled-control titles.

Cross-language drift:

- New `apps/api/internal/domain/permission/vocabulary_drift_test.go` reads
  `packages/API_Client/src/domain/permissions/permissions-vocabulary.ts` and asserts:
  - `PERMISSION_ROLES` equals `permission.RoleLadder()`,
  - `PERMISSION_ACTIONS` equals `permission.AllActions()`,
  - `ACTION_SETS` equals `permission.AllActionSets()` actions,
  - `ACCESS_AUDIT_ACTIONS` equals `audit.AccessActions()`.
  Same pattern as `provisioning/vocabulary_drift_test.go`; skip with `t.Skipf` if the file is not
  readable, so a server-only checkout still builds.

---

## 8. Sequence

1. **Server: catalog.** `permission/catalog.go` + tests; `permission_catalog_handler.go`; DTOs;
   route; codegen.
2. **Server: members.** `mfa_enabled` join + DTO; `FindAllByOrganization`; `ListMembersByStatus`;
   storage/service/handler tests.
3. **Server: audit persistence.** Migration 104; `Entry.OrgID`; repository/separate-store
   changes; `List`/`Count` shared builder; logger `List`/`Count`; tests.
4. **Server: audit events.** `RequestMeta` + middleware; `AccessEvent` + `Logger.Access`;
   service setters; write points in member/invitation services; `CancelInvitation` signature;
   GraphQL/REST call-site updates; tests (both transports).
5. **Server: audit read API.** `access_audit_handler.go` + DTOs + routes + CSV export + tests.
6. **Codegen.** Run the full pipeline; commit generated SDK/RQ files; fix any selector/barrel
   errors.
7. **Client: domain + hooks + MSW.** Vocabulary, mappers, validators, hooks, fixtures, MSW index.
8. **Client: route + gate + nav.** Tab-aware route, `CapabilityGate`, `canAny`, nav `requires`,
   i18n skeleton.
9. **Client: Members tab.** Table, filters, stats, role dialog, lifecycle actions, invite modal,
   invalidation.
10. **Client: Review tab.** Matrix + action sets from catalog.
11. **Client: Audit tab.** Filters, table, drawer, pagination, export.
12. **Verify.** Tests, build, codegen drift, manual checks; update `AGENTS.md`/memory; delete this
    contract when merged.

Do not start step 7 before steps 1-6 are merged: the client must codegen against the real
contract, not a hand-written guess.

---

## 9. Decisions and rationale

- **The catalog is the only way the UI learns role permissions.** The mock hardcodes
  `defaults.go`; that is acceptable in a throwaway mock, not in the product. A server catalog
  keeps the Review page and the enforcement path from drifting, and matches the existing
  "never recompute a capability from a role" rule.
- **`members.read` guards the catalog; `audit.read` guards the audit.** No new action is
  introduced. The Permissions page is member/access administration, and the existing actions
  already express that authority. A `permissions.*` pair is reserved for a future grant API; do
  not add dead actions now.
- **Custom grants are deferred.** The engine and table exist, but the REST route guard checks a
  wildcard scope. A per-device grant would be invisible to `requireScope`, so a UI that offered
  it would lie. Phase 2 must first add a resource-aware guard (`requireResourceScope`) or
  register scope resolvers and teach the guard to use `GrantsResolved` with the target device.
  Only then does a grant editor make sense. The Review page is read-only, so it does not depend
  on this.
- **Teams/device groups are deferred** for the same reason plus the missing HTTP API.
- **Audit is an access audit, not a log browser.** It records successful access changes and
  invitation lifecycle events. It is org-scoped; pre-migration rows without `org_id` are
  excluded rather than guessed. This is a conscious trade-off: a smaller truthful audit is better
  than a cross-tenant leak.
- **Audit writes live in application services, not handlers.** Both REST and GraphQL can change
  membership; a handler-only audit would miss one transport. Request metadata (IP/UA/trace)
  travels in the context so the service does not take transport-shaped parameters.
- **The Invitations tab is out of scope and is removed later.** The user asked to ignore it;
  building it now would create a second place to manage the same lifecycle.
- **The Members tab may overlap the Admin → Users page temporarily.** Admin → Users remains the
  account/session surface; Permissions → Members is the organisation membership/role surface.
  Reconciling the duplicate role/suspend/remove actions (moving them out of Admin → Users) is a
  follow-up, not part of this contract.

---

## 10. Follow-ups (not Phase 1)

1. Remove the `Invitations` tab from `pageTabs`/`appNav` and delete its placeholder.
2. Custom grant editor, after a resource-aware route guard exists.
3. Device-group/team CRUD and team grants.
4. Instance/deployment permissions page for `instance_admin` and `instance.*` capabilities.
5. Auditing denied access attempts (`result: blocked`) on the member/invitation denial paths.
6. Pagination for `GET /organizations/:id/members` if organisations grow beyond a few hundred
   members; the Members tab currently needs the full set for stats.
7. Reconcile Admin → Users and Permissions → Members so membership actions have one home.
8. Add a route guard to `DELETE /v1/invitations/:id` (and the inviter list) for consistency with
   the other member routes; the in-handler check is correct today but invisible to the route
   audit.

---

## 11. Definition of done

Server:

- `go test ./internal/domain/permission/... ./internal/audit/... ./internal/infrastructure/storage/... ./internal/api/...`
  passes (Go at the repo toolchain path; `GOTOOLCHAIN=local`).
- `golangci-lint run` passes for the touched packages (if the binary is available).
- New routes appear in `swag` and the route contract test still passes.
- Cross-org isolation test proves an org admin cannot read another org's audit rows.
- A migration test proves 104 is idempotent and that the separate store upgrades.

Client:

- `cd apps/VyzoriX_web && npx tsc --noEmit` clean.
- `npx vitest run` green.
- `./node_modules/.bin/vite build` clean (the pnpm filter name is `@vyzorix/vyoriX`, not
  `VyzoriX_web`).
- `python3 scripts/strip_comments.py --check` reports 0 changes.
- `i18n-language.test.tsx` still passes (en/fr key parity).
- No client code derives a role's permissions; `rg "viewer.*device.read|ROLE_GRANTS"` finds
  nothing in the product UI (the mock is excluded).

Product:

- An admin sees Permissions with Members / Review / Audit; an operator sees no Permissions nav
  item and a direct URL returns the denied panel.
- A role change, suspension, reinstatement, removal, and invitation create/cancel/accept appear
  in the Audit tab with actor, target, and old → new values.
- Export downloads a CSV that opens without executing any cell.
- A suspended member is visible in Members and can be reinstated.

When all of this is merged, **delete this document** and record the durable facts in `AGENTS.md`
and the daily memory log.
