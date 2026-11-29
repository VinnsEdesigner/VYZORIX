# Organisation Settings — Requirements Contract

Status: **specification.** Written before implementation. Delete this file once every
requirement below is built and verified, as was done for the instance-authority contract.

Scope: the settings an **organisation** owns and every member inherits, and the page an
administrator uses to change them. Personal preferences are the *other* tier of the same
cascade and are covered only where the two interact.

---

## 1. What exists today, and what is wrong with it

The organisation settings endpoint stores a **fixed set of columns**:

```
org_settings: timezone, date_format, week_start, theme, alert_cooldown_minutes, default_thresholds
```

and the client cascade inherits only four of them (`InheritablePreferenceKeys`:
`theme`, `timezone`, `date_format`, `week_start`).

Three problems:

1. **The set is closed and in code.** Adding an org-level default for anything else — say
   `density`, or `table_page_size` — needs a migration, a column, a DTO field, a resolver
   entry and a client field. Every new setting is five edits in four layers.
2. **The cascade is hand-written per key.** `ResolvePreferences` walks a hard-coded key
   list and only handles **string** values, so a boolean or numeric org default cannot be
   inherited at all even if a column existed.
3. **There is no organisation settings page.** The endpoint exists and is permission-gated,
   but no console surface reads or writes it. An administrator cannot change their
   organisation's defaults from the product.

## 2. How Grafana solves the same problem (the model this follows)

Grafana does not add a column per setting. It has **one `preferences` table** keyed by
*who owns the row*:

```
preferences(id, org_id, user_id, team_id, version,
            theme, timezone, week_start, home_dashboard_uid,
            json_data)        -- everything else lives in json_data
```

and **one component** (`SharedPreferences`) rendered with a `preferenceType` of
`'user' | 'org' | 'team'` and a `resourceUri`. The same form, the same fields, the same save
path — only the owner differs.

Resolution is a **cascade over the same shape**, applied field by field:

```
system defaults  →  organisation  →  team  →  user
```

Each tier overrides only the fields it has actually set. A field left unset at one tier
falls through to the next; the merge is per-field, never per-row, so an org can set the
timezone without clobbering a user's theme.

Two access-control details are worth copying:

- separate read and write actions (`orgs.preferences:read` / `orgs.preferences:write`), so a
  member can inherit settings without being able to read the admin page, and an org admin can
  be granted write without full org administration;
- the org page **confirms before saving**, because the change reaches every member.

## 3. Design decision: per-option storage, not a JSON blob

Grafana's `json_data` column is convenient but it is exactly the shape this codebase already
tried for user preferences and then had to validate with an allowlist, because an untyped blob
accepts anything. This contract keeps the **cascade** and the **single shared component** from
Grafana but stores settings as **one row per option**:

```
organization_settings_option(
    organization_id  TEXT NOT NULL,
    key              TEXT NOT NULL,      -- "theme", "timezone", "table_page_size", ...
    value            TEXT NOT NULL,      -- JSON-encoded scalar or list
    updated_by       TEXT,
    updated_at       INTEGER NOT NULL,
    PRIMARY KEY (organization_id, key)
)
```

Why rows rather than a blob:

- **A key that was never set is absent, not `""`.** The cascade depends on "unset" meaning
  *inherit*; a blob with empty strings cannot distinguish that from "explicitly cleared".
- **The allowlist is enforced per row** by the same schema that already validates user
  preferences, so both tiers accept exactly the same vocabulary.
- **A change is auditable per option** — `updated_by` / `updated_at` answer "who changed the
  default page size, and when", which a single row cannot.
- **Adding a setting needs no migration**: a new key is a new row, and the schema entry is
  the only code change.

## 4. Requirements — storage and API

**Requirement S1** A new table `organization_settings_option` as above, with the primary key
`(organization_id, key)` so one organisation has at most one value per option. Index
`organization_id` for the full-set read.

**Requirement S2** The existing `org_settings` columns (`timezone`, `date_format`,
`week_start`, `theme`, and the numeric/JSON columns) are **migrated into the new table once**
and the old columns stop being read for the cascade. The columns may stay for the endpoints
that still serve them; the cascade reads only the new table, so there is one answer.

**Requirement S3** `GET /v1/organizations/:id/settings` returns the organisation's **explicit**
values only — never system defaults — as a flat `{ key: value }` map. A member with
`settings.read` on the org may call it: they must be able to see the defaults they inherit.

**Requirement S4** `PATCH /v1/organizations/:id/settings` accepts a flat map and upserts each
key. A `null` or empty-string value **deletes the row** (clears the option so the next tier
applies) rather than storing a meaningless value. Guarded by `settings.write` on the org.

**Requirement S5** Both endpoints validate every key and value against the **same schema the
user-preference endpoint uses** (`IsKnownPreferenceKey` + `validatePreference`). An unknown key
is `400`, not silently stored — the two tiers must accept exactly the same vocabulary or the
cascade has keys that can be inherited but never set.

**Requirement S6** A write is audited: `admin_action` with the key, old value and new value,
attributed to the caller. A bulk PATCH writes one entry per changed key, so the trail names
what actually moved.

## 5. Requirements — the cascade

**Requirement C1** Effective settings resolve as **system default → organisation → user**,
applied **per key**. A key the user has not set falls through to the organisation; a key the
organisation has not set falls through to the system default.

**Requirement C2** The cascade must handle **every value kind the schema allows** — string,
boolean, integer, string list — not only strings. The current implementation silently drops
non-string org values, so a boolean org default would be stored and never inherited.

**Requirement C3** The resolved set is returned to the client with its provenance: each key
carries `{ value, source: 'user' | 'organization' | 'system' }`. Without it the settings page
cannot show *why* a value is what it is, and a member cannot tell "the org set this" from "this
is the default".

**Requirement C4** Resolution is server-side. A member cannot read `org_settings` through the
admin endpoint, so the client cannot perform the merge itself — the server must, exactly as
`ResolveTheme` already does.

**Requirement C5** An empty organisation context skips the org tier rather than failing: a
user with no organisation selected still gets their own preferences and the system defaults.

## 6. Requirements — client

**Requirement U1** A new page at `/admin/organization-settings` (or under the existing
"Organisation defaults" tab) renders **one control per option**, grouped: appearance, locale,
tables, notifications. It is the organisation tier of the same form a person sees on their own
preferences page.

**Requirement U2** Each control shows the **effective value and where it came from** — "inherited
from organisation", "set by you", "system default" — so an administrator can see what they are
about to override, and a member can see what is being imposed on them.

**Requirement U3** The page is **read-only** without `settings.write` on the organisation: a
member sees the inherited defaults but every control is disabled with the reason shown. This is
a convenience, not the gate — the API refuses the write regardless.

**Requirement U4** Saving **confirms first**, naming that the change applies to every member of
the organisation. The confirmation is the same shape as the one Grafana uses for org
preferences.

**Requirement U5** Clearing a control restores inheritance rather than setting an empty value:
"Use default" sends `null` for that key and the row is deleted.

**Requirement U6** After a successful save the client refetches the resolved set, so the page
shows the new effective values rather than optimistically guessing the cascade.

## 7. Out of scope

- **Team-level preferences.** Grafana has a third tier; VYZORIX has no team concept, and
  inventing one to complete the cascade would be building a feature nobody asked for.
- **Per-organisation feature flags or quotas.** Different concern; the existing settings
  columns for those stay as they are.
- **A general key/value store.** The option table is typed by the preference schema, not a
  free-form store.

## 8. Acceptance

1. An org admin sets `density = compact` for the organisation; a member who has never set it
   sees `compact` with source `organization`, in a browser they have never used before.
2. The same member overrides `density` in their own preferences; they see their own value with
   source `user`, and the organisation default is unchanged for everyone else.
3. The member clears their override; they fall back to `compact`, source `organization`.
4. The admin clears the organisation value; everyone falls back to the system default.
5. A non-admin opening the page sees the resolved values, every control disabled, and the API
   returns `403` for a write attempt.
6. An unknown key is `400` on both the org and user endpoints.
7. Every write appears in the activity log with the key, old value and new value.

---

# Part II — Organisation policy settings

Status: **implemented; keep until feature 1 (enforced preferences) lands.** Sections 1–8 are
implemented (migration 106 now carries the option table, the
`organization_settings_option` store, the cascade with provenance, `GET|PATCH
/v1/organizations/:id/preferences`). This part extends the same page with settings that
are **organisation-only**: a person can never set them, inherit them, or override them.

**Built so far (Part II):** feature 2 (capability kill-switches, with schedules) and
feature 3 (membership: MFA, invitation expiry, allowed domains, lockout) — tabs
`Capabilities` and `Membership`. Features 4 and 6 — tabs `Retention` and `Notifications` —
are built on the same page in the same shape (a tab of rows, one detail route per key,
read-only without `settings.write`, confirm-before-save), and verified live against the API.

- **Feature 1 (enforced preferences) is NOT built.** Neither the `enforced` flag on the
  option table, nor the cascade precedence, nor the UI is present. `Preferences` on this
  page is the plain org-defaults form ported from `/admin/default-preferences`.
- **Retention enforcement is real:** the `retention` worker is registered in
  `cmd/api/api_main.go`, runs hourly per organisation, and `RetentionService.RunOnce` is
  what makes the setting a fact rather than a stored number.
- **Notification floor enforcement is real:** `notification.Service.SetSeverityFloorSource`
  is wired in `wire_gen.go` and applied before any channel is chosen.

---

## 9. What is different about these settings

Sections 1–8 store *defaults*: a member inherits an org value unless they chose their own.
The settings below are not defaults. They are decisions the organisation makes about
itself, and a member has no personal counterpart to override them with.

That has four consequences this part must respect.

1. **They are not preferences, so they do not live in the option table.** Section 3 is
   explicit that the option table is "typed by the preference schema, not a free-form
   store", and section 7 lists a general key/value store as out of scope. Reusing
   `organization_settings_option` would give a member a key they can never set and would
   make the cascade resolve a tier that has no user-side equivalent. They get their own
   typed store (requirement P1).
2. **Their vocabulary is not `preferenceSchema`.** They are validated against their own
   schema, because "which preference keys exist" and "which policies exist" are separate
   questions that change for separate reasons.
3. **A member may need to see them.** Policy that applies to a person should be visible to
   that person even when they cannot change it — the same reasoning as section 4's S3,
   where read is wider than write.
4. **Absent means "not configured", not "off".** A policy that was never set must not
   silently behave like the strictest or the loosest option. Each policy below states what
   its unset state means.

## 10. Requirements — storage and API for policy

**Requirement P1** A new table `organization_policy`:

```
organization_policy(
    organization_id  TEXT NOT NULL,
    key              TEXT NOT NULL,   -- "mfa_required", "telemetry_retention_days", ...
    value            TEXT NOT NULL,   -- JSON-encoded scalar or list
    updated_by       TEXT,
    updated_at       INTEGER NOT NULL,
    PRIMARY KEY (organization_id, key)
)
```

Same shape as the option table and for the same reasons: an unset policy is an absent row,
and `updated_by`/`updated_at` answer who changed it and when. It is a separate table
because it is a separate vocabulary with a separate lifetime.

**Requirement P2** `GET /v1/organizations/:id/policy` returns the organisation's explicit
policy values as a flat `{ key: value }` map, and for each key the value it would fall back
to when unset. A member with `settings.read` may call it: a person is entitled to know the
rules that apply to them.

**Requirement P3** `PATCH /v1/organizations/:id/policy` accepts a flat map and upserts each
key. A `null` or empty-string value **deletes the row**, returning the key to its unset
behaviour. Guarded by `settings.write`.

**Requirement P4** Every key and value is validated against a `policySchema` that is
declared in the domain layer, next to the policy it governs. An unknown key or an
out-of-range value is `400`. Unlike the preference schema, a policy has **no "clear by
empty string" ambiguity**: `null` clears, and any other value must be valid.

**Requirement P5** A write is audited with `admin_action`, one entry per changed key,
carrying the key, the old value and the new value — the same shape as section 4's S6.

**Requirement P6** Policy resolution is server-side and cached per request, never per
process: a policy change must take effect on the next request, not on restart. Where a
policy is consulted on a hot path (the scope guard), the read is one indexed query per
organisation, not per route.

## 11. Requirements — enforced preferences (feature 1)

The highest-value addition, because it needs no new vocabulary: several keys already in
`preferenceSchema` are policy-shaped rather than taste, and an organisation should be able
to make one binding.

**Requirement E1** An organisation may mark a preference key **enforced**. The option row
gains an `enforced` flag; an enforced key's org value overrides every member's personal
value.

**Requirement E2** The cascade becomes, per key, highest precedence first:

```
enforced organisation value  >  user value  >  organisation default  >  system default
```

An enforced value reports `source: 'organization'` with `enforced: true`, so a client can
say "set by your organisation and locked" rather than presenting an override that will not
work.

**Requirement E3** Only keys the organisation may sensibly bind can be enforced. Taste
(`theme`, `density`, `text_scale`) must never be enforceable — locking a person's theme is
hostile and has no compliance justification. The enforceable set is declared in the domain
and is exactly:

```
mask_sensitive, analytics_consent, idle_timeout_minutes,
confirm_destructive, step_up_actions, notify_severity_floor
```

**Requirement E4** Enforcing a key requires `settings.write`. The client must not offer it
otherwise, and the API refuses it regardless.

**Requirement E5** Clearing enforcement (not the value) returns the key to a plain default:
members' personal values apply again.

## 12. Requirements — capability kill-switches (feature 2)

**Requirement K1** An organisation may switch off a dangerous capability for **every**
member, regardless of role. The switchable set is exactly:

```
shell.execute, usb.attach, command.execute, device.deploy
```

Each is a real permission action, so a kill-switch is a deny over an action the guard
already evaluates. `pty` is deliberately absent: there is no such action — the terminal and
its recordings are both gated on `shell.execute`, so switching that off already closes them.
A switch for a name no route carries would be a setting that silently does nothing.

**Requirement K2** A kill-switch is enforced in the **scope guard**, not in each handler:
`requireScope` denies a disabled action with `403` even when the caller's role would
otherwise grant it. This is the one place every gated route already passes through, so a
new route cannot forget the check.

**Requirement K3** A kill-switch never grants anything. It is a deny layer over the
existing engine: `effective = role ∪ grants`, then `minus kill-switches`. A viewer still
cannot do what a viewer never could.

**Requirement K4** The denial is distinguishable from "insufficient role": it returns a
message naming the policy, so an operator is not left guessing why a capability their role
grants is refused.

**Requirement K5** The console is told: `/v1/me/capabilities` omits a killed action from the
org namespace, so "button shown ⇒ server allows" stays true and the UI does not offer a
capability that will be refused.

**Requirement K6** Switching a capability off is audited like any other policy write, and
the audit entry names the capability.

## 13. Requirements — membership policy (feature 3)

Scoped deliberately: only the four decisions below are organisation settings. Session
lifetime and concurrent-session limits are **personal only** and are explicitly out of
scope here.

**Requirement M1 — require MFA for members.** When set, a member of the organisation who
has not enrolled MFA is refused a session in that organisation. The check runs at login for
the organisation the session will be placed in, and at organisation selection for a session
that already exists. A user with no MFA is told to enrol, not simply refused.

**Requirement M2 — invitation expiry.** `expiry_days`, an integer in `1..30`, replacing the
hard-coded `InvitationDefaultTTL` of 7 days. It applies to invitations created after the
setting changes; an invitation already issued keeps the expiry it was created with, so
shortening the window cannot retroactively invalidate an outstanding link.

**Requirement M3 — allowed invitation domains.** A list of domains. When non-empty, an
invitation may only be sent to an address in one of them; an address outside the list is
`400` with the reason. An empty list means no restriction, not "deny all". The comparison is
case-insensitive on the domain part only, and matches the whole domain — `acme.io` must not
admit `evil-acme.io` or `acme.io.attacker.net`.

**Requirement M4 — auto-suspend after N failed logins.** An integer. When set, a member of
the organisation is suspended after N consecutive failed logins, where N is the
organisation's value rather than the deployment default of 5. Suspension is the existing
`suspended` membership state, so reinstating uses the existing path.

**Requirement M5** A membership policy that would lock out the last administrator is
refused, the same guard the member routes already apply.

## 14. Requirements — retention policy (feature 4)

**Requirement R1** Three settings, in days: `telemetry_retention_days`,
`audit_retention_days`, `log_retention_days`. Each is an integer; unset means "keep
forever", which is today's behaviour and must stay the default.

**Requirement R2** A retention setting must actually delete. Today
`audit.Repository.Cleanup` exists but **is never called** — there is no worker — and
telemetry cleanup is a manual admin endpoint. This requirement adds the scheduled worker
that applies each organisation's retention, so the setting is a fact rather than a stored
number.

**Requirement R3** The worker is per organisation and cannot delete another organisation's
rows. Retention is a tenant boundary, not a global sweep.

**Requirement R4** An audit retention shorter than the deployment's own minimum is refused,
so a tenant cannot erase its own trail faster than policy allows. The floor is declared in
the domain next to the setting.

**Requirement R5** A retention run is recorded once per organisation per run, not once per
deleted row — the log says "removed N rows older than D days", which is what a reader needs
and what keeps the trail from being flooded by its own cleanup.

## 15. Requirements — notification policy (feature 6)

**Requirement N1** `notify_severity_floor`: the lowest severity the organisation will
deliver. One of `info`, `warning`, `critical`; unset means deliver everything (today's
behaviour).

**Requirement N2** Severity is derived from the notification's event type, because
`EventData` carries no severity field today. The mapping is declared in the domain next to
the event types, so it is one table rather than a judgement made at each call site:

```
critical: threshold_breach, device_offline, error, command_failed
warning:  update_available, registration_request
info:     device_online
```

**Requirement N3** The floor is applied **before** any channel is chosen, so it suppresses
email, push, Slack and webhook alike. Applying it per channel would let a channel added
later forget the check.

**Requirement N4** The floor suppresses, it never escalates: a floor of `critical` does not
turn a warning into a critical. It drops what is below it.

**Requirement N5** `notify_severity_floor` is one of the keys feature 1 may enforce, so an
organisation can make its floor binding rather than a default a member may raise.

## 16. Requirements — client (Part II)

**Requirement U7** The organisation settings page lives at
`/organizations/:organizationId/settings` and is organised as **tabs**, one per group, so
the page stays one route while growing:

```
Preferences  (sections 1–8, existing)
Policy       (enforced preferences, feature 1)
Capabilities (kill-switches, feature 2)
Membership   (feature 3)
Retention    (feature 4)
Notifications(feature 6)
```

The tab set is data-driven from one declaration, so a later group is a new entry rather than
a new page and a new route.

**Requirement U8** A tab the caller cannot write is rendered **read-only**, not hidden: a
member is entitled to see the policy that applies to them (P2). Only tabs whose content the
caller may not read at all are omitted.

**Requirement U9** Every write confirms first and names the blast radius, because these
reach every member — the same guard as section 6's U4.

## 17. Out of scope for Part II

- **Session lifetime and concurrent-session limits.** Personal only, by explicit decision.
  They remain on the account page and are not organisation settings.
- **Branding.** No infrastructure exists and the theme system is global; a half-built
  branding system is worse than none.
- **Per-organisation feature quotas and the team tier.** Unchanged from section 7.
- **SSO / SAML / OIDC.** Nothing exists to hang it on; it is its own project.

## 18. Acceptance — Part II

1. An admin marks `mask_sensitive` enforced; a member who set it to `false` sees `true` with
   source `organization`, enforced, and cannot override it.
2. Clearing enforcement returns the member to their own value.
3. An admin disables `shell.execute`; an admin's own shell command is refused with a message
   naming the policy, and `/v1/me/capabilities` no longer lists `shell.execute`.
4. The kill-switch does not let a viewer run a command they could not run before.
5. `mfa_required` set, a member without MFA is refused a session in that organisation and is
   told to enrol.
6. `expiry_days = 1` applies to a new invitation; an invitation issued before the change
   keeps its original expiry.
7. `allowed_invitation_domains = ["acme.io"]` admits `a@acme.io` and refuses `a@evil-acme.io`
   and `a@acme.io.attacker.net`.
8. `auto_suspend_after = 3` suspends a member on the third failed login, not the fifth.
9. `audit_retention_days = 30` causes the worker to delete this organisation's audit rows
   older than 30 days and no other organisation's.
10. `notify_severity_floor = critical` suppresses a `device_online` notification on every
    channel and still delivers `device_offline`.
11. A member opening the page sees every tab read-only, and the API returns `403` for a write.
12. Every write in 1–10 appears in the activity log with the key, old value and new value.
