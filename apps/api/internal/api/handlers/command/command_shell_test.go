package command

import (
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/command"
)

// The shell endpoint's job is to turn a command record into a state an operator can
// act on: "delivered" is *working*, and only a completed DOCKER_ENABLE is "ready".
// These are the mappings that decide what the UI shows, so they are tested directly
// rather than through a dispatch that needs a device and a database.

func TestShellStatusFromCommand(t *testing.T) {
	completed := time.Now().Unix()

	for _, tc := range []struct {
		name    string
		cmd     *command.Command
		want    string
		enabled bool
	}{
		{
			name:    "enable pending is pairing",
			cmd:     &command.Command{Command: command.TypeShellEnable, Status: command.StatusPending},
			want:    "pairing",
			enabled: true,
		},
		{
			name:    "enable delivered is pairing, not ready",
			cmd:     &command.Command{Command: command.TypeShellEnable, Status: command.StatusDelivered},
			want:    "pairing",
			enabled: true,
		},
		{
			name:    "enable completed is ready",
			cmd:     &command.Command{Command: command.TypeShellEnable, Status: command.StatusCompleted, CompletedAt: &completed},
			want:    "ready",
			enabled: true,
		},
		{
			name:    "enable failed is failed",
			cmd:     &command.Command{Command: command.TypeShellEnable, Status: command.StatusFailed, FailureReason: "no space"},
			want:    "failed",
			enabled: true,
		},
		{
			name:    "disable delivered is disabling",
			cmd:     &command.Command{Command: command.TypeShellDisable, Status: command.StatusDelivered},
			want:    "disabling",
			enabled: false,
		},
		{
			name:    "disable completed is disabled",
			cmd:     &command.Command{Command: command.TypeShellDisable, Status: command.StatusCompleted},
			want:    "disabled",
			enabled: false,
		},
		{
			name:    "cancelled stays cancelled",
			cmd:     &command.Command{Command: command.TypeShellEnable, Status: command.StatusCancelled},
			want:    "cancelled",
			enabled: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := shellStatusFromCommand(tc.cmd)

			if got.State != tc.want {
				t.Errorf("state = %q, want %q", got.State, tc.want)
			}
			if got.Enabled != tc.enabled {
				t.Errorf("enabled = %v, want %v", got.Enabled, tc.enabled)
			}
		})
	}
}

func TestShellStatusFromCommandCarriesTheDeviceResult(t *testing.T) {
	cmd := &command.Command{
		Command:    command.TypeShellEnable,
		DispatchID: "disp-1",
		Status:     command.StatusFailed,
		// The device's own sentence: the step that failed and why.
		FailureReason: "provisioning failed at 'shell': no space left on device",
	}

	got := shellStatusFromCommand(cmd)

	if got.DispatchID != "disp-1" {
		t.Errorf("dispatchId = %q", got.DispatchID)
	}
	if got.FailureReason == "" {
		t.Error("the failure reason must be carried so the operator sees the step")
	}
}

func TestLatestShellCommand(t *testing.T) {
	// FindByDeviceID orders newest first, so the first shell command wins and
	// unrelated commands before it are skipped.
	cmds := []*command.Command{
		nil,
		{Command: command.TypeShellExec, Status: command.StatusCompleted},
		{Command: command.TypeShellEnable, Status: command.StatusDelivered, DispatchID: "newest"},
		{Command: command.TypeShellEnable, Status: command.StatusCompleted, DispatchID: "older"},
	}

	got := latestShellCommand(cmds)

	if got == nil || got.DispatchID != "newest" {
		t.Fatalf("latest = %+v, want the newest shell command", got)
	}
}

func TestLatestShellCommandNone(t *testing.T) {
	cmds := []*command.Command{
		{Command: command.TypeShellExec},
		{Command: command.TypeAppStart},
	}

	if got := latestShellCommand(cmds); got != nil {
		t.Fatalf("got %+v, want nil", got)
	}
}

func TestShellCommandRiskTiers(t *testing.T) {
	// Enabling installs software, so it is High; disabling is a reversible
	// setting change; status has no side effects.
	for name, want := range map[string]command.RiskTier{
		command.TypeShellEnable:  command.RiskTierHigh,
		command.TypeShellDisable: command.RiskTierMedium,
		command.TypeShellStatus:  command.RiskTierZero,
	} {
		if got := command.LookupRiskProfile(name).Tier; got != want {
			t.Errorf("%s tier = %q, want %q", name, got, want)
		}
	}
}
