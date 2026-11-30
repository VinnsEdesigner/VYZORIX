package audit

import (
	"strings"
	"testing"
)

// TestEveryActionHasAMessage is the guard for "the log says what happened".
//
// A bare identifier ("admin_action") tells a reader that something occurred and nothing
// more. Every action therefore has a sentence, and this test fails when a new action is
// added without one, rather than letting it reach production as an unreadable row.
func TestEveryActionHasAMessage(t *testing.T) {
	all := []Action{
		ActionLoginSuccess, ActionLoginFailed, ActionLogout, ActionRegister,
		ActionPasswordChange, ActionPasswordReset, ActionEmailVerify,
		ActionMFAEnabled, ActionMFADisabled, ActionMFALogin,
		ActionSessionRevoked, ActionAccountLocked, ActionAccountUnlocked,
		ActionCSRFFailure, ActionSigningFailure, ActionRateLimitExceeded,
		ActionAPIClientCreated, ActionAPIClientRevoked, ActionAPIClientSecretRotated,
		ActionSigningKeyRotated, ActionAdminAction,
		ActionUpdatePushed, ActionUpdateCancelled, ActionUpdateSyncStarted, ActionUpdateSyncFailed,
		ActionSettingsChanged, ActionWebhookTest, ActionWebhookSecretRotated,
		ActionMFAVerifyAttempt, ActionMFAVerifySuccess, ActionMFAVerifyFailed,
		ActionServiceAccountCreated, ActionServiceAccountUpdated, ActionServiceAccountDeleted,
		ActionAPIKeyCreated, ActionAPIKeyUpdated, ActionAPIKeyRevoked, ActionAPIKeyDeleted, ActionAPIKeyRotated, ActionAPIKeyFailed,
		ActionCommandExecuted, ActionPTYSessionOpened, ActionPTYSessionClosed,
		ActionDeploySucceeded, ActionDeployFailed, ActionDeployRolledBack, ActionDeployApplied,
		ActionDeployCredentialNew, ActionDeployCredentialOff, ActionDeploySecretSet, ActionDeploySecretUnset,
	}

	for _, action := range all {
		// AdminAction composes its message from the specific action it carries, so it is
		// covered by describeAction rather than the table; everything else must be in it.
		if action == ActionAdminAction {
			continue
		}

		if _, ok := actionMessages[action]; !ok {
			t.Errorf("action %q has no message; add one to actionMessages", action)
		}
	}
}

// TestComposeMessageNamesTheSubject proves the sentence says what was acted on, not only
// what kind of thing happened.
func TestComposeMessageNamesTheSubject(t *testing.T) {
	got := composeMessage(&Entry{Action: ActionDeploySucceeded, ResourceID: "dev-0001"})
	if !strings.Contains(got, "dev-0001") {
		t.Fatalf("message = %q, want it to name the device", got)
	}
}

// A device id in metadata is used when the writer put the subject there instead of in the
// resource id, which the deploy path does.
func TestComposeMessageFallsBackToMetadataSubject(t *testing.T) {
	got := composeMessage(&Entry{
		Action:   ActionDeployFailed,
		Metadata: map[string]string{"device_id": "dev-0002"},
	})
	if !strings.Contains(got, "dev-0002") {
		t.Fatalf("message = %q, want it to name the device from metadata", got)
	}
}

// An unknown action still reads as words rather than a raw identifier.
func TestComposeMessageHumanisesUnknownActions(t *testing.T) {
	got := composeMessage(&Entry{Action: Action("rotate_signing_key")})
	if got != "Rotate signing key" {
		t.Fatalf("message = %q, want %q", got, "Rotate signing key")
	}
}

// AdminAction must say which admin action, since that is the whole point of the fix.
func TestDescribeActionNamesTheSpecificAction(t *testing.T) {
	if got := describeAction("delete_user", "jane@acme.io"); got != "Deleted user jane@acme.io" {
		t.Fatalf("describeAction = %q", got)
	}
	if got := describeAction("revoke_user_session", "bob@acme.io"); !strings.Contains(got, "session") {
		t.Fatalf("describeAction = %q, want it to say a session was revoked", got)
	}
}

// A preference change must name the key and both values, so the entry says what moved
// rather than only that an administrator changed something.
func TestDescribePreferenceActionNamesKeyAndValues(t *testing.T) {
	got := describePreferenceAction(map[string]string{
		"key":       "density",
		"old_value": "comfortable",
		"new_value": "compact",
	}, "org-1")

	for _, want := range []string{"density", "comfortable", "compact", "org-1"} {
		if !strings.Contains(got, want) {
			t.Fatalf("describePreferenceAction = %q, want it to contain %q", got, want)
		}
	}
}

// Clearing an option has no new value; the message must say it was unset, not read as
// "changed ... from compact" with the change left implicit.
func TestDescribePreferenceActionSaysUnset(t *testing.T) {
	got := describePreferenceAction(map[string]string{
		"key":       "density",
		"old_value": "compact",
		"new_value": "",
	}, "org-1")

	if !strings.Contains(got, "unset") {
		t.Fatalf("describePreferenceAction = %q, want it to say the option was unset", got)
	}
}

// A policy change goes through the same describer with its own noun, so the entry
// names the policy that moved rather than the resource it belongs to.
func TestDescribePolicyActionNamesKey(t *testing.T) {
	got := describePolicyAction(map[string]string{
		"key":       "mfa_required",
		"old_value": "",
		"new_value": "true",
	}, "org-1")

	for _, want := range []string{"policy", "mfa_required", "true", "org-1"} {
		if !strings.Contains(got, want) {
			t.Fatalf("describePolicyAction = %q, want it to contain %q", got, want)
		}
	}
	if strings.Contains(got, "preference") {
		t.Fatalf("describePolicyAction = %q, must not call a policy a preference", got)
	}
}
