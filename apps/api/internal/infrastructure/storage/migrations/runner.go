package migrations

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// ledgerDDL is the applied-step ledger. seq mirrors the step's order so a schema
// version can still be reported, but name is the identity: renaming or
// reordering a step never re-applies it.
const ledgerDDL = `CREATE TABLE IF NOT EXISTS schema_migrations (
	name       TEXT PRIMARY KEY,
	seq        INTEGER NOT NULL DEFAULT 0,
	applied_at INTEGER NOT NULL
)`

// Run applies every step this database has not recorded yet.
func Run(db *sql.DB) error {
	if err := ensureLedger(db); err != nil {
		return fmt.Errorf("failed to create migrations table: %w", err)
	}

	applied, err := appliedSteps(db)
	if err != nil {
		return fmt.Errorf("failed to read applied migrations: %w", err)
	}

	// Each step runs inside its own transaction so a partial failure (a table
	// rebuild that drops the old table but fails to rename the new one) rolls
	// back atomically. SQLite WAL supports transactional DDL.
	for _, s := range Steps() {
		if applied[s.ID] {
			continue
		}

		tx, err := db.Begin()
		if err != nil {
			return fmt.Errorf("migration %q failed to begin tx: %w", s.ID, err)
		}

		if err := s.Apply(tx); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migration %q failed: %w", s.ID, err)
		}

		if err := recordStep(tx, s); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("failed to record migration %q: %w", s.ID, err)
		}

		if err := tx.Commit(); err != nil {
			return fmt.Errorf("migration %q failed to commit: %w", s.ID, err)
		}

		fmt.Printf("Applied migration %s\n", s.ID)
	}

	return nil
}

// ensureLedger creates the ledger, converting a version-keyed ledger in place so
// a database built by the old runner keeps its applied set.
func ensureLedger(db *sql.DB) error {
	legacy, err := legacyLedger(db)
	if err != nil {
		return err
	}
	if legacy {
		return convertLegacyLedger(db)
	}

	_, err = db.Exec(ledgerDDL)
	return err
}

// legacyLedger reports whether schema_migrations still has the old
// (version INTEGER PRIMARY KEY, applied_at) shape.
func legacyLedger(db *sql.DB) (bool, error) {
	rows, err := db.Query(`PRAGMA table_info(schema_migrations)`)
	if err != nil {
		return false, err
	}
	defer func() { _ = rows.Close() }()

	var hasVersion, hasName bool
	for rows.Next() {
		var (
			cid     int
			name    string
			typ     string
			notnull int
			dflt    sql.NullString
			pk      int
		)
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return false, err
		}
		switch name {
		case "version":
			hasVersion = true
		case "name":
			hasName = true
		}
	}
	if err := rows.Err(); err != nil {
		return false, err
	}

	return hasVersion && !hasName, nil
}

// convertLegacyLedger rewrites a version-keyed ledger into the name-keyed one.
// The old runner skipped every step at or below the highest recorded version, so
// that single number describes the applied set — including versions that no
// longer exist as steps (92 and 93 were folded into 91).
func convertLegacyLedger(db *sql.DB) error {
	var maxVersion int
	if err := db.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&maxVersion); err != nil {
		return fmt.Errorf("read legacy ledger: %w", err)
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`DROP TABLE IF EXISTS schema_migrations_v2`); err != nil {
		return err
	}
	if _, err := tx.Exec(strings.Replace(ledgerDDL, "schema_migrations", "schema_migrations_v2", 1)); err != nil {
		return err
	}

	now := time.Now().UTC().UnixMilli()
	for _, s := range Steps() {
		if s.Seq > maxVersion {
			continue
		}
		if _, err := tx.Exec(
			`INSERT OR IGNORE INTO schema_migrations_v2 (name, seq, applied_at) VALUES (?, ?, ?)`,
			s.ID, s.Seq, now,
		); err != nil {
			return fmt.Errorf("carry over migration %q: %w", s.ID, err)
		}
	}

	if _, err := tx.Exec(`DROP TABLE schema_migrations`); err != nil {
		return err
	}
	if _, err := tx.Exec(`ALTER TABLE schema_migrations_v2 RENAME TO schema_migrations`); err != nil {
		return err
	}

	return tx.Commit()
}

func appliedSteps(db *sql.DB) (map[string]bool, error) {
	rows, err := db.Query(`SELECT name FROM schema_migrations`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	applied := make(map[string]bool, 128)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		applied[name] = true
	}

	return applied, rows.Err()
}

func recordStep(tx *sql.Tx, s Step) error {
	_, err := tx.Exec(
		`INSERT INTO schema_migrations (name, seq, applied_at) VALUES (?, ?, ?)`,
		s.ID, s.Seq, time.Now().UTC().UnixMilli(),
	)
	return err
}
