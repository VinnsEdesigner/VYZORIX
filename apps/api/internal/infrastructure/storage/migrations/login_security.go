// SPDX-License-Identifier: Apache-2.0
// schema group: login_security (reconstructed from the live Turso schema)

package migrations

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
		{ID: "create_account_lockouts", Apply: migrate_login_security_account_lockouts},
		{ID: "create_failed_login_attempts", Apply: migrate_login_security_failed_login_attempts},
	},
}
