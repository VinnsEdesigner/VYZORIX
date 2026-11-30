# PRD: Profile → Security (MFA, step-up, sessions, known browsers)

**Status:** Draft for review
**Scope:** Client UI + required server extensions
**Area:** `/profile?tab=security` and the server auth/session/device services

## 1. Summary

Turn the existing Security tab from a session list and a disabled placeholder into a complete account-security surface:

- MFA enrollment and lifecycle (TOTP, backup codes, recovery, disable)
- Per-action step-up confirmation (MFA/password re-auth) for sensitive actions
- Session lifetime policy (absolute expiry, idle timeout, current-session details)
- Known browsers/devices (fingerprint continuity, trust, revoke, new-device notices)
- Security activity and policy-source visibility (user vs organisation-enforced)

The client cannot be built safely on the current server APIs: the MFA enrollment flow is internally inconsistent, the login MFA step is not bound to a challenge, and the security preferences are stored but never enforced.

## 2. Current state

### 2.1 What already exists

| Area | Current implementation |
|---|---|
| MFA endpoints | `GET /auth/mfa/status`, `POST /auth/mfa/enroll`, `/verify-setup`, `/enable`, `/disable`, `/verify-backup`, `/regenerate-backup-codes`, public `/auth/mfa/verify` |
| MFA session gate | `Session.MFAVerifiedAt`; sessions created before MFA enablement are rejected |
| Sessions | List, current session, concurrent check, revoke one/all; fixed server TTL of 7 days |
| Preferences | Server-backed `idle_timeout_minutes`, `step_up_actions`, `confirm_destructive`, `mask_sensitive`, with org enforcement and resolved values |
| Known devices | Persistent `known_devices` / `known_device_signals`; fingerprint from IP + email + UA + headers |
| Client security tab | Session list, idle-timeout selector, disabled “step-up” section |
| Client profile | MFA status badge only; “Manage” button is disabled |

### 2.2 Gaps found

1. **MFA enrollment is broken.**
   - `EnrollMFA` returns a secret but does not persist a pending secret.
   - `VerifySetupMFA` verifies the code against the user’s existing stored secret.
   - `EnableMFA` verifies the code and then stores `req.Token` (the TOTP code) as the MFA secret.
   - The response DTO is `WebhookSecretResult`, so the client never receives an otpauth URI or backup codes at the right step.
2. **Login MFA is not challenge-bound.** `POST /auth/mfa/verify` accepts `user_id` + `code`; knowing a user ID and a valid TOTP is enough to obtain a session without the password step.
3. **MFA status is too thin.** Only a boolean; no enrolled-at, backup-code count, org requirement, last verification, or method.
4. **`VerifyMFACode` always creates a session.** It cannot be reused for step-up without creating a new session.
5. **Security preferences are stored but not enforced.** `idle_timeout_minutes`, `step_up_actions`, `confirm_destructive` are never read by server guards.
6. **Idle expiry is not implemented.** Sessions have no `last_activity_at`; only the fixed 7-day absolute expiry exists.
7. **Cookie/session lifetime mismatch.** Cookie max age defaults to 1 day while the server session TTL is 7 days.
8. **Known devices are not exposed or used.** No list/remove endpoint; `ShouldNotifyLogin` is never called; every new device is auto-trusted; IP is part of the fingerprint, so an IP change looks like a new device.
9. **No browser fingerprint from the client.** The server only sees IP/UA/Accept headers.
10. **No account-action step-up service.** The existing confirmation service is device-command-specific (command + device + single-use token).
11. **Session list lacks useful state.** No last activity, MFA-verified state, or step-up freshness.

## 3. Goals

- A user can enable, verify, disable, and recover MFA entirely from the Security tab.
- Sensitive actions can require a fresh MFA/password confirmation according to a user/org policy.
- A user can see and control every active session and every known browser.
- Idle sessions expire server-side, not only in the UI.
- Organisations can enforce MFA, idle timeout, destructive confirmation, and step-up actions; users see which values are enforced.
- Security events are visible and auditable.

## 4. Non-goals

- WebAuthn/passkeys as a first-class second factor (recommended follow-up, not in the first slice).
- Passwordless login.
- Replacing the existing device-command confirmation flow.
- Organisation-wide policy authoring UI (already exists in Settings).
- Hardware-key attestation or device posture checks.

## 5. User stories

### US-001: Enable MFA
**As a user**, I want to scan a QR code, verify a 6-digit code, and receive backup codes, so my account is protected by a second factor.

**Acceptance criteria**
- [ ] “Enable MFA” starts an enrollment and shows a QR code plus a copyable secret.
- [ ] The QR/secret expires if not verified within 10 minutes.
- [ ] A valid code enables MFA and shows 8 single-use backup codes once.
- [ ] The user must acknowledge saving the backup codes before the dialog closes.
- [ ] The Security tab updates to “MFA enabled” without a page reload.
- [ ] The server stores the new secret only after successful verification.

### US-002: MFA challenge at login
**As a user with MFA**, I want the login MFA step to be tied to my password attempt, so a user ID plus a code cannot create a session.

**Acceptance criteria**
- [ ] Password login returns a short-lived, single-use challenge token when MFA is required.
- [ ] The MFA verify request presents the challenge token, not a raw user ID.
- [ ] An expired, reused, or mismatched challenge is rejected.
- [ ] Failed attempts are rate-limited and audited.

### US-003: Disable or recover MFA
**As a user**, I want to disable MFA or regenerate backup codes only after proving possession of the current factor.

**Acceptance criteria**
- [ ] Disable requires a valid TOTP code or an unused backup code.
- [ ] Regenerate backup codes requires a valid TOTP code and invalidates the old codes.
- [ ] Disabling MFA revokes other sessions or requires re-login.
- [ ] The action is audited.

### US-004: Step-up for sensitive actions
**As a user**, I want a clear confirmation prompt before creating an API key, revoking sessions, rotating secrets, or wiping a device, so a stolen session cannot perform those actions silently.

**Acceptance criteria**
- [ ] The Security tab lists actions that require extra confirmation.
- [ ] The list is editable unless an organisation enforces it.
- [ ] A protected action returns a structured “step-up required” response when the session is not fresh.
- [ ] The client opens a step-up modal (TOTP, backup code, or password).
- [ ] A successful step-up allows the action once for a short window (default 5 minutes).
- [ ] The same action from an API key is refused unless an explicit step-up mechanism is designed.

### US-005: Session lifetime
**As a user**, I want to choose an idle timeout and see when my current session expires.

**Acceptance criteria**
- [ ] The idle-timeout selector saves to the server and shows whether the value is user-set or org-enforced.
- [ ] The server rejects an idle session after the effective timeout.
- [ ] The client warns before idle logout and clears auth state on expiry.
- [ ] The current session shows created, last active, absolute expiry, and idle expiry.
- [ ] The session list shows last activity and MFA-verified state.

### US-006: Known browsers
**As a user**, I want to see the browsers that have accessed my account and remove ones I do not recognise.

**Acceptance criteria**
- [ ] The Security tab lists known browsers with first/last seen, last IP, current marker, and trust state.
- [ ] A user can forget a browser; forgetting it revokes sessions tied to that fingerprint where possible.
- [ ] A new browser login triggers an in-app/email notification (respecting notification preferences).
- [ ] A new browser is untrusted until the user completes a step-up or explicitly trusts it.
- [ ] The fingerprint is a signal, not a standalone authentication factor.

### US-007: Security activity
**As a user**, I want a short recent-security timeline so I can spot unexpected changes.

**Acceptance criteria**
- [ ] The tab shows recent events: logins, new devices, MFA changes, step-ups, session revocations, API key changes.
- [ ] Events link to the existing personal activity log where possible.
- [ ] No secrets or token values appear in the timeline.

## 6. Functional requirements

### MFA policy

- FR-0: MFA is optional by default. It becomes mandatory when the selected organisation policy requires it, or when the account holds the instance-admin role.
- FR-0a: An instance admin without MFA is placed in an enrollment-required state after password login; only account, MFA, logout, and organization-selection routes remain usable until enrollment completes.
- FR-0b: An organisation that requires MFA keeps the existing behaviour: the session is created but is not placed into that organisation until the member enrolls.

### MFA

- FR-1: `POST /auth/mfa/enroll` creates a pending enrollment (`enrollment_id`, encrypted pending secret, 10-minute expiry) and returns `{ enrollment_id, secret, otpauth_uri, expires_at }`.
- FR-2: `POST /auth/mfa/verify-setup` accepts `{ enrollment_id, code }`, verifies against the pending secret, enables MFA, stores the secret, generates backup codes, deletes the pending row, and returns `{ enabled: true, backup_codes, enrolled_at }`.
- FR-3: `GET /auth/mfa/status` returns `{ enabled, required_by_org, enrolled_at, last_verified_at, backup_codes_remaining, method }`.
- FR-4: `POST /auth/mfa/disable` accepts a TOTP code or backup code; requires a fresh step-up when MFA is enabled; revokes other sessions.
- FR-5: `POST /auth/mfa/regenerate-backup-codes` requires TOTP or a fresh step-up; invalidates old codes and returns the new codes once.
- FR-6: `POST /auth/login` returns `{ requires_mfa, mfa_challenge_token, expires_at }` instead of exposing only `user_id`.
- FR-7: `POST /auth/mfa/verify` accepts `{ challenge_token, code }`; the challenge is single-use, short-lived, and bound to the user and the password attempt.
- FR-8: Backup codes are hashed, single-use, counted, and never returned again after the one-time display.

### Step-up / extra confirmation

- FR-9: Define a server action catalog: `api-keys`, `sessions`, `secret-rotate`, `device-wipe`, and the destructive-action group.
- FR-10: Effective policy resolves organisation-enforced values over user preferences over defaults.
- FR-11: A `RequireStepUp(action)` guard runs after authentication/authorisation and before the handler.
- FR-12: When step-up is required and the session lacks a fresh proof, respond `428 Precondition Required` with `{ code: "step_up_required", action, methods, challenge_id }`.
- FR-13: `POST /auth/step-up/request` issues a challenge bound to the user, session, action, and optional resource.
- FR-14: `POST /auth/step-up/verify` accepts a TOTP code or backup code when MFA is enabled. When MFA is not enabled the user may choose either to enroll MFA or receive an email OTP; password alone is not accepted.
- FR-15: Step-up proofs are single-use for high-risk actions and action-scoped.
- FR-16: API keys are refused for step-up-protected actions unless the key has `step_up_exempt = true` **and** its owner currently has MFA enabled. The exemption is set per key, audited, and fails closed if the owner disables MFA.
- FR-16a: The API-key create/update endpoints accept `step_up_exempt`. The client only offers it when the owner has MFA enabled, with a warning that the key can perform protected actions without a fresh challenge.

### Sessions

- FR-17: Add `last_activity_at` and `step_up_at` to sessions.
- FR-18: Update last activity on authenticated requests, throttled (for example at most once per minute).
- FR-19: Session validation rejects a session whose idle time exceeds the effective `idle_timeout_minutes` (`0` means no idle limit).
- FR-20: Align cookie max age with the server session lifetime.
- FR-21: `GET /auth/sessions` includes `last_activity_at`, `mfa_verified_at`, `is_current`, and `idle_expires_at`.
- FR-22: Add `GET /auth/session` for the current session’s absolute expiry, idle expiry, last activity, and step-up freshness.
- FR-23: Revoking the current session or all sessions clears the client auth state immediately.

### Known browsers / fingerprint

- FR-24: Store a client-supplied browser fingerprint as a separate signal; never treat it as a credential.
- FR-25: Extend known-device records with label, browser, OS, last IP, trusted-at, revoked-at.
- FR-26: Add `GET /auth/devices` and `DELETE /auth/devices/:id`.
- FR-27: New devices are untrusted until a step-up succeeds or the user explicitly trusts them.
- FR-28: Send a new-device notification (in-app/email per preferences) when a new or changed device signs in.
- FR-29: “This wasn’t me” revokes all sessions and prompts a password reset.

### Security activity

- FR-30: Emit audit events for MFA enroll/verify/disable/regenerate, step-up request/success/failure, session revoke, device trust/forget, and new-device login.
- FR-31: Expose a personal security-activity feed or reuse the personal activity-log endpoint with a security filter.

## 7. Server-side extensions

### 7.1 Data model

| Table | Change |
|---|---|
| `auth_sessions` | add `last_activity_at INTEGER`, `step_up_at INTEGER`, `step_up_actions TEXT` (JSON) |
| `users` | add `mfa_enrolled_at INTEGER`, `mfa_last_verified_at INTEGER`; keep backup-code count derivable |
| `mfa_enrollments` (new) | `id`, `user_id`, `secret_ciphertext`, `expires_at`, `created_at`, `attempts` |
| `mfa_challenges` (new) | `id`, `user_id`, `token_hash`, `expires_at`, `consumed_at`, `attempts`, `created_at` |
| `step_up_challenges` (new) | `id`, `user_id`, `session_id`, `action`, `resource`, `method`, `code_hash`, `expires_at`, `consumed_at`, `attempts`, `created_at` |
| `api_keys` | add `step_up_exempt INTEGER NOT NULL DEFAULT 0` |
| `known_devices` | add `label`, `browser`, `os`, `last_ip`, `trusted_at`, `revoked_at`, `trusted_until` |
| `known_device_signals` | add kind `browser` |

### 7.2 New/changed endpoints

| Method | Endpoint | Purpose |
|---|---|---|
| POST | `/v1/auth/mfa/enroll` | Start enrollment; returns enrollment id, secret, otpauth URI |
| POST | `/v1/auth/mfa/verify-setup` | Verify pending secret; enable and return backup codes |
| GET | `/v1/auth/mfa/status` | Detailed status |
| POST | `/v1/auth/mfa/disable` | TOTP/backup code + step-up |
| POST | `/v1/auth/mfa/regenerate-backup-codes` | Re-auth and return new codes |
| POST | `/v1/auth/mfa/verify` | Challenge-token-bound login verification |
| POST | `/v1/auth/step-up/request` | Issue an action-bound challenge |
| POST | `/v1/auth/step-up/verify` | Verify TOTP/backup/password and mark the session |
| GET | `/v1/auth/session` | Current session policy state |
| GET | `/v1/auth/devices` | Known browsers |
| DELETE | `/v1/auth/devices/:id` | Forget a browser |
| GET | `/v1/auth/security/activity` | Personal security timeline (optional if logs are reused) |

### 7.3 Middleware and services

- `SessionPolicy` service: resolves effective idle timeout, touches activity, validates idle expiry, aligns cookie lifetime.
- `StepUp` service: action catalog, challenge lifecycle, proof verification, session marking, audit.
- `MFAChallenge` service: login challenge issue/consume.
- `KnownDevice` service: list, forget, trust, notification decision.
- `RequireStepUp(action)` middleware.
- `TouchSessionActivity` middleware (throttled write).
- Effective-preference resolver shared with the existing preferences cascade.

### 7.4 Audit events

`mfa_enroll_started`, `mfa_enabled`, `mfa_verify_failed`, `mfa_disabled`, `mfa_backup_regenerated`, `mfa_backup_used`, `step_up_requested`, `step_up_succeeded`, `step_up_failed`, `session_idle_expired`, `session_revoked`, `device_trusted`, `device_forgotten`, `new_device_login`.

## 8. Client-side changes

### 8.1 Security tab sections

1. **MFA** — status, enable wizard, backup codes, disable, regenerate.
2. **Extra confirmation** — action checklist (`api-keys`, `sessions`, `secret-rotate`, `device-wipe`), destructive toggle, policy-source badges.
3. **Sessions** — current session summary, idle timeout, session table with last activity/expiry/MFA state, revoke actions.
4. **Known browsers** — list, current marker, trust/forget, new-device notice.
5. **Recent security activity** — compact timeline.

### 8.2 New hooks/components

- `useMfaStatus`, `useMfaEnroll`, `useMfaVerifySetup`, `useMfaDisable`, `useMfaRegenerateBackupCodes`
- `useStepUp` (request/verify), `StepUpModal`
- `useCurrentSession`, `useSessionPolicy`
- `useKnownDevices`, `useForgetDevice`
- `useSecurityActivity`
- `MfaEnrollmentDialog`, `BackupCodesDialog`, `IdleTimeoutSelect`, `PolicySourceBadge`
- API key create/edit toggle `step_up_exempt` (disabled with “Enable MFA first” when MFA is off)

### 8.3 Client behavior

- Global idle watchdog with warning before expiry and hard logout at expiry.
- Handle `401 session_idle_expired` by clearing auth state and redirecting to login with a message.
- Handle `428 step_up_required` by opening the step-up modal and retrying the original request after success.
- Disable controls whose preference is org-enforced and show “Managed by your organisation”.
- Never persist the MFA secret or backup codes beyond the one-time display.

## 9. Security considerations

- MFA secrets must be encrypted at rest; backup codes hashed.
- MFA challenge tokens and step-up challenges must be single-use, short-lived, and bound to user + session/action.
- Do not log secrets, codes, tokens, or full fingerprints.
- Rate-limit MFA verify and step-up verify; reuse lockout/audit.
- Browser fingerprints are spoofable signals; do not use them as the sole factor. Prefer WebAuthn/passkeys for strong device binding.
- Step-up must fail closed when policy cannot be read.
- API keys cannot perform step-up-protected account actions.
- New-device notifications must not reveal whether an account exists to an unauthenticated caller.

## 10. Phasing

1. **Phase 0 — make MFA real:** fix enrollment persistence, detailed status, challenge-bound login verify, backup-code lifecycle.
2. **Phase 1 — session policy:** last activity, idle enforcement, current-session endpoint, cookie alignment, client countdown.
3. **Phase 2 — step-up:** action catalog, challenge service, guard, sensitive-route wiring, step-up modal.
4. **Phase 3 — known browsers:** device list/forget/trust, new-device notification, fingerprint signal.
5. **Phase 4 — security activity:** audit events and timeline.
6. **Phase 5 — optional WebAuthn/passkeys** for high-risk actions.

## 11. Success metrics

- A user can enable MFA without leaving the Security tab.
- 100% of protected actions return `step_up_required` when the session is stale.
- Idle sessions are rejected server-side at the configured timeout.
- Every session and known browser is visible and revocable.
- No MFA/step-up secret appears in a response after the one-time display.

## 12. Decisions (locked)

1. **MFA policy:** optional by default; mandatory when the selected organisation requires it; mandatory for instance admins.
2. **Step-up without MFA:** the user may choose MFA enrollment or an email OTP. Password-only is not accepted.
3. **Session model:** fixed 7-day absolute expiry plus an idle timeout. Activity does not extend the absolute expiry.
4. **Browser identity:** client fingerprint signal plus server signals. Fingerprints are never a standalone credential.
5. **New-browser trust:** a new browser is untrusted until a step-up succeeds. After step-up the user may explicitly trust that browser for a bounded period.
6. **Step-up catalog:** eight action sets plus the destructive group:

| # | Set | Example routes |
|---|---|---|
| 1 | `api-keys` | create, rename, rotate, revoke, delete API keys |
| 2 | `sessions` | revoke one session, revoke all other sessions |
| 3 | `secret-rotate` | rotate notification webhook secret, mint/revoke deploy credentials |
| 4 | `device-wipe` | wipe/factory-reset and other critical device commands |
| 5 | `password-change` | change password |
| 6 | `mfa-disable` | disable MFA, regenerate backup codes |
| 7 | `org-delete` | delete an organisation |
| 8 | `member-role-change` | change role, transfer ownership, suspend/reinstate a member |
| 9 | `destructive` | generic destructive actions controlled by `confirm_destructive` (permanent deletes, bulk deletes, organisation destructive zone) |

The first eight are values in `step_up_actions`; the ninth is the existing `confirm_destructive` boolean and is enforced by the same step-up guard.

7. **API keys:** refused for step-up-protected actions by default. A key may carry `step_up_exempt = true` only while its owner has MFA enabled; then it can call the catalogued actions without a fresh step-up. If the owner disables MFA the exemption fails closed and the client shows that MFA is required to keep it.

## 13. Trusted-browser grant (proposed)

A trusted browser is recorded with `trusted_until` (default 30 days). It suppresses new-browser notices and may satisfy step-up for the medium-risk sets (`api-keys`, `sessions`, `secret-rotate`) without a fresh code. High-risk sets (`device-wipe`, `password-change`, `mfa-disable`, `org-delete`, `member-role-change`, `destructive`) always require a fresh challenge. Trust can be withdrawn from the Known Browsers list at any time.
