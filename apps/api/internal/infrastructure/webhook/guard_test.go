package webhook_test

import (
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/webhook"
)

// The private-address escape exists so a developer can point a notification at a receiver
// on their own machine. These tests pin that it stays opt-in: the same loopback URL is
// refused by the default client and accepted by the one built with the flag. All three
// construction sites now share this one decision, so one test covers all of them.
func TestLoopbackIsRefusedByDefault(t *testing.T) {
	const loopback = "http://localhost:8099/hook"

	if err := webhook.ValidateURL(loopback); err == nil {
		t.Fatal("the production guard must refuse a plain-http loopback URL")
	}

	if err := webhook.NewForConfig(false).CheckURL(loopback); err == nil {
		t.Fatal("NewForConfig(false) must keep the production guard")
	}
}

func TestLoopbackIsAllowedOnlyWithTheFlag(t *testing.T) {
	const loopback = "http://localhost:8099/hook"

	if err := webhook.NewForConfig(true).CheckURL(loopback); err != nil {
		t.Fatalf("NewForConfig(true) must accept a loopback URL, got: %v", err)
	}
}

// A remote https URL is fine either way; the flag must not change that.
func TestPublicHTTPSIsAcceptedWithAndWithoutTheFlag(t *testing.T) {
	const remote = "https://example.com/hook"

	for _, allow := range []bool{false, true} {
		if err := webhook.NewForConfig(allow).CheckURL(remote); err != nil {
			t.Fatalf("NewForConfig(%v) must accept a public https URL, got: %v", allow, err)
		}
	}
}

// The guard still refuses a plain-http public host, even with the flag: the flag is about
// private addresses, not about dropping TLS.
func TestPlainHTTPToAPublicHostIsStillRefused(t *testing.T) {
	if err := webhook.NewForConfig(true).CheckURL("http://example.com/hook"); err == nil {
		t.Fatal("a plain-http public URL must still be refused")
	}
}
