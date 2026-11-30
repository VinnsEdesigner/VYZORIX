package storage

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

// TestUpgradeLegacyLedger opens a copy of a database built by the version-keyed
// runner and reports what the name-keyed ledger converted it to. Scratch check,
// deleted once verified.
func TestUpgradeLegacyLedger(t *testing.T) {
	src := os.Getenv("LEGACY_DB")
	if src == "" {
		t.Skip("LEGACY_DB not set")
	}

	dir := t.TempDir()
	dst := filepath.Join(dir, "legacy.db")
	for _, suffix := range []string{"", "-wal", "-shm"} {
		in, err := os.Open(src + suffix)
		if err != nil {
			continue
		}
		out, err := os.Create(dst + suffix)
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		if _, err := io.Copy(out, in); err != nil {
			t.Fatalf("copy: %v", err)
		}
		_ = out.Close()
		_ = in.Close()
	}

	s, err := Open(DefaultConfig(dst))
	if err != nil {
		t.Fatalf("open legacy: %v", err)
	}
	defer s.Close()

	var shape string
	if err := s.DB().QueryRow(`SELECT group_concat(name, ',') FROM (SELECT name FROM pragma_table_info('schema_migrations') ORDER BY cid)`).Scan(&shape); err != nil {
		t.Fatalf("ledger shape: %v", err)
	}
	var count, maxSeq int
	if err := s.DB().QueryRow(`SELECT COUNT(*), COALESCE(MAX(seq),0) FROM schema_migrations`).Scan(&count, &maxSeq); err != nil {
		t.Fatalf("ledger counts: %v", err)
	}
	t.Logf("ledger columns=%s rows=%d maxSeq=%d (steps=%d)", shape, count, maxSeq, len(migrations))

	if count != len(migrations) {
		t.Errorf("carried over %d steps, want %d", count, len(migrations))
	}
	if shape != "name,seq,applied_at" {
		t.Errorf("ledger not converted: %s", shape)
	}
}
