# Logs — Requirements Contract

Status: **specification.** Written before implementation. Delete this file once every
requirement below is built and verified, as was done for the provisioning contract.

## 1. What "logs" means here, and what it is not

A log entry is a **recorded, user-visible activity**: something happened, who caused it, and
which resource it touched. It is an audit trail a person reads, not the server's own stdout.

It is **not**:

- Raw `slog` output. Request paths, latency and internal warnings are diagnostics for an
  operator with shell access, not a product surface. Streaming them would leak every tenant's
  traffic into one view and there is no honest way to scope a process-wide log per user.
- Instance-wide. There is no "everyone's activity" view for an ordinary member. The closest
  thing is the existing `audit.read` surface, which is admin-only and org-scoped.

The model this follows is the one already in the codebase: `audit_logs` (who did what, to
what, with what result) is the source. Events and per-device logs are a separate concern and
are not what this contract covers.

## 2. One endpoint, instance-admin only, two scopes

The whole log is **deployment authority**, not org authority: an entry names an actor, a
resource and a request, and the stream spans organisations. So every route is gated on
**instance admin** (`requireInstanceScope(admin.users)`). An org `super_admin` holds
`audit.read` for their own org and is still refused here — that is deliberate, and it was
verified live: an org super_admin gets `403 insufficient instance authority`.

Within that gate there are two scopes, both readable by the same instance admin:

### 2.1 Personal scope

- Every audit entry whose actor is the caller. Filters by the authenticated user id taken
  from the session — never from a request parameter.
- Works with **no organisation selected**, which is why the route does not require an org
  context.

### 2.2 Organisation scope

- Activity recorded against the caller's current organisation.
- Requires an organisation context. Without one it is a `400`, because there is no org to
  scope to; it is a data problem, not a permission one, since the caller is already an
  instance admin.

### 2.3 What each scope may show

| Scope | Rows | Gate |
|:--|:--|:--|
| Personal | audit entries where `actor` is the caller | instance admin |
| Organisation | audit entries where `org_id` is the caller's current org | instance admin + org context |

Neither scope widens access: personal is one actor's rows, organisation is one org's rows.

## 3. Org attribution — the gap that must be closed first

`audit_logs` today has `user_id` but **no `org_id`**. An org-scoped read therefore cannot be
done correctly: filtering by actor is not the same as filtering by organisation, and joining
through `organization_members` would show entries from every org the person belongs to.

**Requirement:** add a nullable `org_id` to `audit_logs` (new migration), populated at write
time from the request's organisation context. Rows written before the column existed have no
org and are therefore **not** shown in any org scope — showing them would be a guess about
which tenant they belong to. Personal scope still shows them, because the actor is known.

The write path must set it from context, not from a caller-supplied field, for the same
reason the read path must.

## 4. API

All routes are under `/v1/logs`, on the authenticated tenant group.

### 4.1 List — personal or organisation

```
GET /v1/logs?scope=personal|organization&limit=&before=&action=&result=&search=
```

- Both routes require instance admin; a non-admin gets `403` before any scope is read.
- `scope` defaults to `personal`. `organization` additionally requires an org context; with
  none it answers `400`.
- `limit` defaults 50, max 200.
- `before` is a cursor: the `created_at` (epoch millis) of the oldest row the client already
  has. Cursor pagination rather than offset, so a busy org does not see rows shift between
  pages.
- `action`, `result` filter exactly. `search` matches the action, resource type/id, actor
  email and trace id, case-insensitively.
- Response rows carry: `id`, `created_at`, `action`, `result`, `actor` (email or id),
  `actor_type`, `resource_type`, `resource_id`, `ip_address`, `trace_id`, `metadata`.
  **No** secret, token or password value ever appears in a row — `metadata` is already
  redacted at write time and must stay so.

### 4.2 Facets — the counts the filter rail needs

```
GET /v1/logs/facets?scope=...
```

Returns counts by `action` and by `result` for the same scope and the same time window the
list uses, so the rail never disagrees with the table. Counts are computed with one grouped
query, not one query per action.

## 5. What is out of scope for this contract

- **Per-device logs.** The existing `/v1/dashboard/device/:imei/logs` and `device_logs`
  table stay as they are. A device-scoped log view is a separate surface with its own
  contract; it is not this page.
- **Live tail.** The mock shows a "Live tail" button. Real-time push of audit rows is not in
  this contract; the page may poll the list endpoint. If live tail is wanted, it gets its own
  requirement rather than being implied by a button.
- **Export.** Same: the mock's Export button is not a requirement here.
- **Retention.** `audit_logs` already has a `Cleanup` path; this contract does not change it.

## 6. Client

- The Logs page is reachable only by an instance admin; it is not shown to anyone else.
- It has a **scope switcher**: "Mine", and "Organisation" only when an org is selected.
- Without an org, the Organisation scope is shown disabled with the reason, so the admin
  understands why rather than seeing an empty table.
- Filters: action, result, free-text search. Cursor "load more", not a page number.
- A row expands to show its metadata and trace id, and offers "copy JSON" and "filter by this
  action". No row offers "open trace" until a trace view exists.

## 7. Acceptance

1. An instance admin with no org sees their own entries and only their own.
2. The same admin, in an org, sees that org's entries and nothing from another org.
3. A non-instance-admin — including an org `super_admin` — is refused `403`.
4. An entry written with an org context carries that `org_id`; a pre-existing entry does not
   appear in any org scope but does appear in its actor's personal scope.
5. No response, log line or error message contains a credential value.
6. `go build`, `go vet`, `golangci-lint`, `go test ./...` and the four drift gates pass; the
   web app typechecks and its tests pass.
