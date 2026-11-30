package storage

import (
	"database/sql"

)

// Migration is one ordered step. Tests apply a prefix of the chain, so the
// Version field is kept alongside the step's own Seq.
type Migration struct {
	Apply   func(*sql.Tx) error
	Name    string
	Version int
}

// migrations is the whole chain, ordered. The schema itself lives in the
// migrations package; this is the flattened view the tests iterate over.
var migrations = migrationChain()

func migrationChain() []Migration {
	steps := Steps()

	out := make([]Migration, 0, len(steps))
	for _, s := range steps {
		out = append(out, Migration{Apply: s.Apply, Name: s.ID, Version: s.Seq})
	}

	return out
}

func runMigrations(db *sql.DB) error {
	return Run(db)
}
