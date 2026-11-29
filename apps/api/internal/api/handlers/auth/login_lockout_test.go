package auth

import (
	"fmt"
	"testing"
)

// TestLoginLockout_StaysBounded proves the lockout map cannot grow without limit
// when an unauthenticated caller sprays unique emails. The map key is
// caller-supplied, so an unbounded map would be a memory DoS.
func TestLoginLockout_StaysBounded(t *testing.T) {
	l := NewLoginLockout()

	for i := 0; i < maxLockoutEntries*3; i++ {
		l.RecordFailed(fmt.Sprintf("spray-%d@example.test", i), "", "127.0.0.1", "ua", 0)
	}

	l.mu.RLock()
	size := len(l.attempts)
	l.mu.RUnlock()

	if size > maxLockoutEntries {
		t.Fatalf("lockout map grew past its cap: size=%d cap=%d", size, maxLockoutEntries)
	}
}

// TestLoginLockout_StillLocks proves the eviction logic did not break the actual
// security behaviour: repeated failures for one account still lock it.
func TestLoginLockout_StillLocks(t *testing.T) {
	l := NewLoginLockout()
	const email = "victim@example.test"

	for i := 0; i < 5; i++ {
		l.RecordFailed(email, "", "127.0.0.1", "ua", 0)
	}

	if !l.IsLocked(email, "") {
		t.Fatal("account should be locked after 5 failed attempts")
	}
}

// TestLoginLockout_ClearUnlocks proves a successful login still clears the counter.
func TestLoginLockout_ClearUnlocks(t *testing.T) {
	l := NewLoginLockout()
	const email = "victim@example.test"

	for i := 0; i < 5; i++ {
		l.RecordFailed(email, "", "127.0.0.1", "ua", 0)
	}
	l.Clear(email, "")

	if l.IsLocked(email, "") {
		t.Fatal("Clear should unlock the account")
	}

	l.mu.RLock()
	_, exists := l.attempts[email]
	l.mu.RUnlock()
	if exists {
		t.Fatal("Clear should drop the entry entirely")
	}
}

// TestLoginLockout_HonoursOrgThreshold is M4: an organisation that sets a
// stricter threshold locks the account at that count, not the deployment default.
func TestLoginLockout_HonoursOrgThreshold(t *testing.T) {
	l := NewLoginLockout()
	const email = "strict@example.test"

	for i := 0; i < 3; i++ {
		l.RecordFailed(email, "", "127.0.0.1", "ua", 3)
	}

	if !l.IsLocked(email, "") {
		t.Fatal("account should lock at the organisation's threshold of 3")
	}
}

// TestLoginLockout_ThresholdZeroFallsBack proves an unset policy keeps the
// deployment default rather than locking on the first failure.
func TestLoginLockout_ThresholdZeroFallsBack(t *testing.T) {
	l := NewLoginLockout()
	const email = "default@example.test"

	for i := 0; i < 4; i++ {
		l.RecordFailed(email, "", "127.0.0.1", "ua", 0)
	}
	if l.IsLocked(email, "") {
		t.Fatal("four failures must not lock under the default threshold of five")
	}

	l.RecordFailed(email, "", "127.0.0.1", "ua", 0)
	if !l.IsLocked(email, "") {
		t.Fatal("the fifth failure must lock under the default threshold")
	}
}

// TestLoginLockout_IsScopedPerOrganization is the model the policy intends: an
// organisation's threshold locks access to *that organisation* for the lockout
// window, not the account out of every organisation it belongs to.
func TestLoginLockout_IsScopedPerOrganization(t *testing.T) {
	l := NewLoginLockout()
	const email = "member@example.test"

	// Three failures in org-a with a threshold of three.
	for i := 0; i < 3; i++ {
		l.RecordFailed(email, "org-a", "127.0.0.1", "ua", 3)
	}
	if !l.IsLocked(email, "org-a") {
		t.Fatal("org-a should be locked after reaching its threshold")
	}

	// The same account is still allowed into a different organisation.
	if l.IsLocked(email, "org-b") {
		t.Error("org-b must not be locked by org-a's failures")
	}

	// And the account-wide record (no organisation) is untouched.
	if l.IsLocked(email, "") {
		t.Error("the account itself must not be locked by one organisation's failures")
	}
}

// TestLoginLockout_LockIsTimeBoxed proves the lock is not a suspension: the record
// is a lock with an expiry, so access returns on its own.
func TestLoginLockout_LockIsTimeBoxed(t *testing.T) {
	l := NewLoginLockout()
	const email = "timed@example.test"

	for i := 0; i < 2; i++ {
		l.RecordFailed(email, "org-a", "127.0.0.1", "ua", 2)
	}

	if retry := l.RetryAfter(email, "org-a"); retry <= 0 {
		t.Fatalf("a locked record must report a retry window, got %v", retry)
	}
}
