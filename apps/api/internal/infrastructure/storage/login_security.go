// SPDX-License-Identifier: Apache-2.0
// schema group: login_security (reconstructed from the live Turso schema)

package storage

import "database/sql"

func migrate_login_security_account_lockouts(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS account_lockouts (
			email TEXT PRIMARY KEY,
			locked_until INTEGER,
			attempt_count INTEGER NOT NULL DEFAULT 0,
			first_attempt_at INTEGER NOT NULL
		)`); err != nil {
		return err
	}
	return nil
}

func migrate_login_security_failed_login_attempts(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS failed_login_attempts (
			email TEXT NOT NULL,
			ip_address TEXT NOT NULL,
			attempted_at INTEGER NOT NULL,
			success INTEGER NOT NULL DEFAULT 0
		)`); err != nil {
		return err
	}
	return nil
}

var groupLoginSecurity = Group{
	Name: "login_security",
	Steps: []Step{
		{ID: "schema_create_account_lockouts", Seq: 200, Apply: migrate_login_security_account_lockouts},
		{ID: "schema_create_failed_login_attempts", Seq: 200, Apply: migrate_login_security_failed_login_attempts},
	},
}
