// SPDX-License-Identifier: Apache-2.0
package migrations

import "database/sql"

// addColumnIfMissing runs alterSQL (an ALTER TABLE ... ADD COLUMN) only when the
// column is not already present, so a re-run is a no-op.
func addColumnIfMissing(tx *sql.Tx, aTable, aColumn, alterSQL string) error {
	rows, err := tx.Query(`PRAGMA table_info("` + aTable + `")`)
	if err != nil {
		return err
	}

	found := false
	for rows.Next() {
		var (
			cid, notnull, pk int
			name, typ        string
			dflt             sql.NullString
		)
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			_ = rows.Close()
			return err
		}
		if name == aColumn {
			found = true
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()

	if found {
		return nil
	}
	_, err = tx.Exec(alterSQL)
	return err
}
