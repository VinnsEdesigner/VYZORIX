package storage

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestDumpFreshSchema is a scratch helper used while consolidating the migration
// chain. It is deleted once the schema comparison is green.
func TestDumpFreshSchema(t *testing.T) {
	out := os.Getenv("SCHEMA_DUMP")
	if out == "" {
		t.Skip("SCHEMA_DUMP not set")
	}

	dir := t.TempDir()
	s, err := Open(DefaultConfig(filepath.Join(dir, "fresh.db")))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()

	dump(t, s.DB(), out)
}

func dump(t *testing.T, db *sql.DB, path string) {
	t.Helper()

	res := map[string]any{}

	rows, err := db.Query(`SELECT type, name, sql FROM sqlite_master WHERE sql IS NOT NULL AND name NOT LIKE 'sqlite_%' ORDER BY type, name`)
	if err != nil {
		t.Fatalf("sqlite_master: %v", err)
	}
	objects := map[string]string{}
	for rows.Next() {
		var typ, name, ddl string
		if err := rows.Scan(&typ, &name, &ddl); err != nil {
			t.Fatalf("scan: %v", err)
		}
		objects[typ+":"+name] = ddl
	}
	_ = rows.Close()
	res["objects"] = objects

	tables, err := db.Query(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		t.Fatalf("tables: %v", err)
	}
	cols := map[string][]string{}
	var tableNames []string
	for tables.Next() {
		var name string
		if err := tables.Scan(&name); err != nil {
			t.Fatalf("scan table: %v", err)
		}
		tableNames = append(tableNames, name)
	}
	_ = tables.Close()

	for _, name := range tableNames {
		cr, err := db.Query(`PRAGMA table_info(` + quoteIdent(name) + `)`)
		if err != nil {
			t.Fatalf("table_info %s: %v", name, err)
		}
		for cr.Next() {
			var cid int
			var cname, ctype string
			var notnull int
			var dflt sql.NullString
			var pk int
			if err := cr.Scan(&cid, &cname, &ctype, &notnull, &dflt, &pk); err != nil {
				t.Fatalf("scan col: %v", err)
			}
			cols[name] = append(cols[name], cname+":"+ctype)
		}
		_ = cr.Close()
	}
	res["columns"] = cols

	b, _ := json.MarshalIndent(res, "", "  ")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}
