// SPDX-License-Identifier: Apache-2.0
// schema group: annotations (reconstructed from the live Turso schema)

package storage

import "database/sql"

func migrate_annotations_annotations(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS annotations (
			id TEXT PRIMARY KEY,
			org_id TEXT NOT NULL,
			title TEXT NOT NULL,
			text TEXT NOT NULL DEFAULT '',
			tags TEXT NOT NULL DEFAULT '[]',
			source TEXT NOT NULL DEFAULT '',
			start_time INTEGER NOT NULL,
			end_time INTEGER,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_annotations_org ON annotations(org_id, start_time DESC)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_annotations_tags ON annotations(tags)`); err != nil {
		return err
	}
	return nil
}

var groupAnnotations = Group{
	Name: "annotations",
	Steps: []Step{
		{ID: "schema_create_annotations", Seq: 200, Apply: migrate_annotations_annotations},
	},
}
