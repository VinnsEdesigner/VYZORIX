package storage

import (
	"database/sql"
	"testing"
)

// migrationStep resolves a step by ID so a test can apply one step in isolation.
func migrationStep(t *testing.T, id string) func(*sql.Tx) error {
	t.Helper()

	step, ok := ByID(id)
	if !ok {
		t.Fatalf("no migration step %q", id)
	}

	return step.Apply
}
