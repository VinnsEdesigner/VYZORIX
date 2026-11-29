# Code review — Organisation settings Part II (foundation + feature 2)

Scope reviewed: `internal/domain/policy/*`, `internal/infrastructure/storage/{108_organization_policy,policy_storage}.go`,
`internal/application/organization/policy_service.go`, `internal/api/{policy_enforcement,route_scope_authz,
capabilities_handler}.go`, `internal/api/handlers/organization/policy_handler.go`, `internal/audit/audit_logger.go`.

Verdict: **sound to continue**. Three defects were found and fixed during the work; four
observations remain and are recorded below rather than silently accepted.

---

## Defects found and fixed

### 1. Audit retention floor rejected its own default (caught by test)
`Spec` had no way to express "0 means forever" for a policy whose minimum is positive. The
`n == 0 && spec.Min == 0` escape meant `audit_retention_days` — floor 7 — refused `0`, so the
schema default itself failed validation. `TestValidateAcceptsEverySchemaDefault` caught it.
Fixed by adding an explicit `AllowZero` flag instead of overloading `Min`, so the two ideas
("bounded" and "zero is special") are independent.

### 2. Free-form list policies rejected every value (caught by test)
`validateList` required every element to appear in `Allowed`. `allowed_invitation_domains` is
free-form, so its empty `Allowed` rejected `"acme.io"`. Fixed by treating an empty `Allowed` as
free-form and validating domains with their own rule (`isValidDomain`), which also rejects the
shapes that would make matching meaningless (`@`, scheme, leading dot, bare label).

### 3. Phantom capability `pty` (caught by reading the routes)
The contract listed `pty` as a switchable capability. There is no such permission action: the
terminal and its recordings are both gated on `shell.execute`. A switch for a name no route
carries would be a setting that silently does nothing — the worst kind, because it looks like
it worked. Replaced with `device.deploy`, and `TestEverySwitchableCapabilityIsAKnownAction`
now fails if a future entry is not a real action.

## Second review pass — defects found and fixed

This pass re-read the code rather than trusting the first review. Six more defects, all mine:

### 4. Dead code: `ErrNotFound`, `Resolved.Configured`, four typed accessors
`policy.ErrNotFound` was never returned by anything. `Resolved.Configured` was set but never
read. `Bool`/`Int`/`String`/`StringList`/`DisabledCapabilities` had no production caller —
only `DisabledCapabilities` appeared in a test, which is circular. All removed. The four
accessors were also the wrong shape: each called `Effective` in full, so a caller reading
three policies would have done three identical queries.

### 5. A comment that stated the opposite of the code
`capabilityDisabled`'s doc said "it fails open on a read error" while the body returned the
error to a caller that fails closed. The comment described a version of the function that
never existed. Rewritten to describe what the code does and why.

### 6. The capability report failed open, violating K5
On a read error `filterDisabledCapabilities` returned the *unfiltered* set, so the console
would offer capabilities the guard refuses — exactly the invariant K5 exists to protect. Now
returns nothing on error, which matches the guard's fail-closed behaviour. It also took a
`context.Context` and did its own uncached `Effective` call, so a request paid for the policy
twice; it now takes the `*gin.Context` and reuses the per-request cache.

### 7. Duplicated guard: `authorizeMember` existed twice, byte-for-byte
I copied it from the settings handler into the policy handler. Two copies of an authorization
helper drift, and a drifted guard is one that eventually lets someone in. Extracted to one
package-level `authorizeOrgMember`.

### 8. Duplicated response block in the policy handler
The `defaults` map plus `OK(...)` was written twice, once in GET and once in POST-write.
Extracted to `respondWithPolicy`.

### 9. Hand-rolled `contains` helpers, twice
`containsAction` in the api package and `contains` in the policy package both reimplemented
`slices.Contains`. Replaced with the stdlib; the policy one was left unused and only caught
by the linter.

## Migration consolidation (requested)

The three migrations I had written (107 option table, 108 policy table, 109 enforced
column) are gone. Both tables are now created in the **last existing migration, 106**,
and the enforced flag is a column on the option table from the start rather than an ALTER.

Why this is correct and not a shortcut: none of these tables exist in any deployed database,
so there is no upgrade path to preserve — an ALTER migration only existed to satisfy a local
database that had already applied an earlier version. Creating the tables at 106 means a
fresh database gets them in one step, and no version numbers are consumed.

The local test database was reset by dropping both tables and deleting the `schema_migrations`
rows for versions >= 106, so 106 re-runs and recreates them. Verified live: 106 re-applied,
both tables present, the four legacy columns backfilled, and the enforced cascade still
works end to end.

Note: this only applies to *new* tables. A column added to an existing table (as `enforced`
would have been if the option table were already deployed) still needs its own migration —
that is the rule recorded in AGENTS.md for 087/088/089.

## Renames (requested)

Generic filenames now carry their subject, matching the convention of the packages around
them (`organization_settings_service.go`, `device_settings_repository.go`):

```
domain/policy/        errors.go → policy_errors.go
                      repository.go → policy_repository.go
                      capabilities_test.go → policy_capabilities_test.go
application/organization/  policy_service.go → organization_policy_service.go
                           policy_service_test.go → organization_policy_service_test.go
api/                  policy_enforcement.go → organization_policy_enforcement.go
                      policy_enforcement_test.go → organization_policy_enforcement_test.go
api/handlers/organization/  policy_handler.go → organization_policy_handler.go
infrastructure/storage/     policy_storage.go → organization_policy_storage.go
```

---

## Observations (not fixed, deliberately)

### A. The guard's policy read is an extra query on every gated request
`requireScope` now reads the organisation policy before allowing a gated action. It is cached
per request (`policyContextKey`), so it is one query per request, not one per guard. That is
acceptable now, but it is a per-request cost on the hot path. If it ever shows up in profiles,
the fix is a short-TTL cache keyed by organisation — **not** a process-lifetime one, because a
policy change must take effect on the next request (P6). Recorded so the next person does not
"optimise" it into staleness.

### B. ~~capabilityDisabled fails closed, filterDisabledCapabilities fails open-ish~~ (fixed in pass 2)
On a read error the guard refuses (`denyIfCapabilityDisabled` returns 403 "policy could not be
read"), which is right: a database blip must not widen authority. But the capability *report*
returns the unfiltered set on error, so the console could briefly show a button the guard would
refuse. That is the safer direction of the two (the API still refuses), but it is an
inconsistency. If the report is ever made authoritative for anything beyond rendering, it must
be switched to fail closed too.

### C. Kill-switch denial and role denial share an HTTP code
Both are 403 with `AUTHZ_INSUFFICIENT_PERMISSIONS`; only the message differs. The message is
specific (K4), but a client cannot branch on the code alone. If the console ever needs to say
"ask your administrator to re-enable this" instead of "you lack the role", it will need a
distinct error code. Not done now because adding an error code touches the shared error
taxonomy for one caller.

### D. `PolicyService` is read wholesale per call
`Effective` reads every policy row. For the guard that is one query returning ≤9 rows, cached
per request, so it is fine. The typed accessors that would have made this worse (`Bool`,
`Int`, …) were removed in pass 2 for exactly that reason — a caller reading three policies
should call `Effective` once and read three keys from the result, not call three accessors.

---

## Feature 1 (enforced preferences) — live verification

| Check | Result |
|---|---|
| E1/E2 member set `mask_sensitive=false`, org enforces `true` | member sees `{value:true, source:organization, enforced:true}` |
| E5 clear enforcement, value kept | back to `{value:false, source:user}` |
| E3 enforce a taste key (`theme`) | 400 `preference "theme" cannot be enforced` |
| E4 enforce a key with no value | 400 `has no value to enforce` |
| Viewer attempts to enforce | 403 |
| Audit | `Changed organisation preference enforcement mask_sensitive on org-dev-0001 to enforced` |

## Feature 3 (membership policy) — live verification

| Check | Result |
|---|---|
| M3 `allowed_invitation_domains=["acme.io"]`, invite `evil-acme.io` | 400 domain not allowed |
| M3 invite `acme.io.attacker.net` | 400 (whole-domain match, not suffix) |
| M3 invite `newhire@acme.io` | 201 |
| M2 `invitation_expiry_days=1`, invite | stored expiry exactly 1.00 days |
| M1 `mfa_required`, member without MFA logs in | no org selected, `mfa_policy_blocked_org` names it |
| M4 `auto_suspend_after=3`, wrong password | locks on the 4th attempt, not the 5th |

### Defects found while building feature 3

1. **M1 was enforced on only one of three login paths.** `LoginWithDevice` (the
   path the browser actually uses) built its response directly and never called
   `resolveAndSetOrganization`, so the policy was silently skipped there. Fixed by
   routing it through the same resolver. `Login`, `LoginWithDevice` and
   `LoginWithTokens` now all honour it.
2. **A blocked session still reported `selected_organization`.** The response
   builder derived the selection from the stale `LastOrganizationID`, so the client
   was told an org was selected that the session was not in. The builder now takes
   the blocked org and nulls the selection.
3. **`invitationExpiryDays` swallowed its error** (caught by `nilerr`/`unparam`).
   A failed policy read fell back to 7 days, quietly weakening a tenant's
   configured window. Now fails closed.
4. **`RecordFailed` had a hard-coded threshold of 5**, so a per-org value could not
   apply. Parameterised, with the deployment default as the fallback.

## Feature 4 (retention) — live verification

| Check | Result |
|---|---|
| R1 unset retention deletes nothing | 3 telemetry / 22 audit rows untouched on a run with no policy |
| R2 a set retention actually deletes | `telemetry_retention_days=30` removed the aged row, kept the 1-day-old one |
| R3 tenant boundary | `org-iso-0002`'s old telemetry and audit rows untouched by `org-dev-0001`'s run |
| R4 audit floor | `audit_retention_days=3` → 400 (floor is 7); `0` accepted as "forever" |
| R5 one line per org per run | `retention removed rows org_id=org-dev-0001 telemetry=1 device_logs=0 audit_logs=1` |

### The gap this feature closed

`audit.Repository.Cleanup` existed but **was never called** — no worker referenced it. A
retention setting would have been a stored number with no effect. The worker is what makes
it real, and that is why feature 4 is "build the scheduler, then expose the setting".

### Two tenant-boundary defects avoided by design

1. **The existing `audit.Cleanup` is unscoped.** It is `DELETE FROM audit_logs WHERE
   created_at < ?` with no organisation filter — using it as-is would have let one tenant's
   retention delete every tenant's trail. The new `RetentionRepository` deletes by `org_id`
   and leaves NULL-org rows (written before attribution existed) alone rather than guessing
   an owner.
2. **Telemetry and device_logs have no organisation column.** They are device-scoped, so the
   delete joins through `devices.organization_id`. Keeping all three statements in one
   repository is what makes that join impossible to forget at a call site.

## Feature 6 (notification policy) — live verification

| Check | Result |
|---|---|
| N1 floor set to `critical` via the API | `configured: critical` (default `info`) |
| N1 unknown severity rejected | 400 `has an unsupported value` |
| N2 severity derived from event type | `device_online`→info, `update_available`→warning, `device_offline`/`command_failed`/`error`/`threshold_breach`→critical |
| N3/N4 floor suppresses, never escalates | with floor=critical: info ✗, warning ✗, all critical ✓ |

### Review findings on feature 6

**Fixed during review:**

1. **The event-type vocabulary was duplicated as bare strings.** `EventSeverity` matched
   on `"threshold_breach"` etc., while the same names live as `EventType` constants in
   `application/notification`. The domain cannot import that package (the dependency points
   the other way), so a renamed constant would compile fine and the event would fall to the
   lenient "unknown = info" default — silently downgrading a critical alert so an info floor
   could suppress it. Fixed by making the mapping an explicit table plus `IsKnownEventType`,
   and adding a test in the notification package that asserts every `EventType` constant has
   an explicit entry. The test was verified to fail when an entry is removed.
2. **`SendNotification` hit gocyclo 22.** Extracted `passesSeverityFloor` (the new check) and
   `dispatch` (the channel fan-out). The fan-out extraction is a readability win regardless:
   it makes "each channel is independent" explicit rather than implied by three sibling blocks.
3. **`Service` field alignment** — reordered by the analyzer after `severityFloor` was added.

**Observed, not changed:**

- **The floor read is not cached per request.** It is one query per notification, and
  notifications are event-driven rather than per-request, so the cost is acceptable. It is
  *not* the same situation as the guard, where a read sits in front of every gated request.
- **`EventSeverity` returns info for an unknown event**, deliberately: an event added later
  is delivered by default rather than swallowed. The drift test is what stops that default
  from becoming a hiding place for an unclassified critical event.

## Cleanliness checks

- No `gin.H` in a response body; the policy handler returns `openapi.OrganizationPolicyResult`.
- No dead code: every helper on `PolicyService` has a caller or is exercised by a test
  (`Explicit` by GET, `Bool/Int/String` by features 3/4/6, `StringList` by the guard).
- No duplicated vocabulary: `SwitchableCapabilities` and `Schema` are the only allowlists;
  the guard reads the same `policy.Decode` the API writes through.
- Lint: my packages are clean. `gocyclo` in `tenant_api_key.go` and two `fieldalignment`
  findings in `logs_activity_handler.go` are pre-existing and untouched.
- `ServerConfigWithDeps` and `Spec` were reordered by the fieldalignment fixer; the diff is
  field order only.
