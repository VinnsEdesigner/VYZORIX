// Command migrate applies the pending schema steps and exits, without starting
// the API server or its background workers.
//
//	go run ./cmd/migrate                                    # local: DATABASE_URL
//	go run ./cmd/migrate --url libsql://db.turso.io --token "$T"
//
// The steps live in internal/infrastructure/storage/migrations; this is the same
// chain the API runs on startup, so pointing it at a database the API has not
// opened yet brings that database up to the current schema. Each step prints as
// it is applied, and a version-keyed ledger is converted in place first.
package main

import (
	"database/sql"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage"
)

func main() {
	var (
		url   = flag.String("url", "", "libsql:// URL (default: $TURSO_DB_URL)")
		token = flag.String("token", "", "auth token for --url (default: $TURSO_DB_URL_TOKEN)")
		path  = flag.String("path", "", "local database file (default: $DATABASE_URL)")
	)
	flag.Parse()

	cfg, target, err := config(*url, *token, *path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}

	fmt.Printf("target: %s\n", target)

	db, err := storage.Open(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	defer func() { _ = db.Close() }()

	var steps int
	if err := db.DB().QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&steps); err != nil {
		fmt.Fprintln(os.Stderr, "error: read ledger:", err)
		os.Exit(1)
	}

	var integrity string
	_ = db.DB().QueryRow(`PRAGMA integrity_check`).Scan(&integrity)

	fmt.Printf("\nschema: %d steps recorded, integrity %s\n", steps, integrity)
}

func config(url, token, path string) (*storage.Config, string, error) {
	if url != "" && path != "" {
		return nil, "", fmt.Errorf("pass --url or --path, not both")
	}

	// An explicit flag always wins over the environment: TURSO_DB_URL is commonly
	// exported in a shell that is also working on a local file.
	if path == "" && url == "" {
		url = os.Getenv("TURSO_DB_URL")
	}

	if url != "" {
		if token == "" {
			token = os.Getenv("TURSO_DB_URL_TOKEN")
		}
		if token == "" {
			return nil, "", fmt.Errorf("--url needs --token or $TURSO_DB_URL_TOKEN")
		}

		return storage.DefaultTursoConfig(url, token), redact(url), nil
	}

	if path == "" {
		path = os.Getenv("DATABASE_URL")
	}
	if path == "" {
		return nil, "", fmt.Errorf("no target: pass --path or --url, or set DATABASE_URL")
	}

	return storage.DefaultConfig(path), path, nil
}

// redact keeps the host so the operator can confirm which database is targeted,
// without echoing anything else out of the connection string.
func redact(url string) string {
	host := strings.TrimPrefix(strings.TrimPrefix(url, "libsql://"), "https://")
	if i := strings.IndexAny(host, "/?"); i >= 0 {
		host = host[:i]
	}

	return "libsql://" + host
}

var _ = sql.ErrNoRows
