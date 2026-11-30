package storage

import (
	"database/sql"
	"testing"

	mig "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage/migrations"
)

// migrationStep resolves a step by ID so a test can apply one step in isolation.
func migrationStep(t *testing.T, id string) func(*sql.Tx) error {
	t.Helper()

	step, ok := mig.ByID(id)
	if !ok {
		t.Fatalf("no migration step %q", id)
	}

	return step.Apply
}
