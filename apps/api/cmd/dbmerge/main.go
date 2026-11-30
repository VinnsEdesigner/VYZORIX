// Command dbmerge copies rows between two VyzoRiX databases, including Turso.
//
// The tooling/scripts/*.py helpers use Python's sqlite3 module and ATTACH, which
// only works on local files. This one speaks to either backend through the same
// drivers the API uses, so a local file and a libSQL endpoint are interchangeable
// on both sides.
//
//	go run ./cmd/dbmerge --from data/permissions-dev.db --to libsql://db.turso.io --to-token "$T"
//	go run ./cmd/dbmerge --from libsql://db.turso.io --from-token "$T" --to data/copy.db
//
// Rows match by primary key (or by whole row when a table has none). A key on
// both sides is left alone unless --on-conflict=source. The target must already
// have the current schema: boot the API once against it, then stop it.
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
	_ "github.com/tursodatabase/libsql-client-go/libsql"
)

// pageSize bounds the rows read per round trip. The key lookup sends one bind
// parameter per key column per row, and SQLite's default limit is 999.
const pageSize = 200

// skipTables are per-database bookkeeping or runtime leases that must never be
// carried between instances.
var skipTables = map[string]bool{
	"schema_migrations": true,
	"sqlite_sequence":   true,
	"server_locks":      true,
}

type options struct {
	tables     map[string]bool
	onConflict string
	dryRun     bool
	strict     bool
}

type column struct {
	name    string
	notNull bool
	hasDflt bool
	pk      int
}

type plan struct {
	table   string
	key     []string
	payload []string
	shared  []string
}

type stats struct {
	inserted  int
	identical int
	diverged  int
	failed    int
}

func (s *stats) add(other stats) {
	s.inserted += other.inserted
	s.identical += other.identical
	s.diverged += other.diverged
	s.failed += other.failed
}

type failure struct {
	table  string
	key    string
	reason string
}

func main() {
	var (
		from      = flag.String("from", "", "source database: a file path or a libsql:// URL")
		to        = flag.String("to", "", "target database: a file path or a libsql:// URL")
		fromToken = flag.String("from-token", "", "auth token for a libsql:// source (default $TURSO_AUTH_TOKEN)")
		toToken   = flag.String("to-token", "", "auth token for a libsql:// target (default $TURSO_AUTH_TOKEN)")
		conflict  = flag.String("on-conflict", "skip", "skip or source: what to do when both sides hold a key")
		table     = flag.String("table", "", "only these tables (comma separated)")
		dryRun    = flag.Bool("dry-run", false, "report the plan and change nothing")
		strict    = flag.Bool("strict", false, "stop at the first row that fails")
	)
	flag.Parse()

	if *from == "" || *to == "" {
		flag.Usage()
		os.Exit(1)
	}
	if *conflict != "skip" && *conflict != "source" {
		fmt.Fprintln(os.Stderr, `error: --on-conflict must be "skip" or "source"`)
		os.Exit(1)
	}

	opts := options{onConflict: *conflict, dryRun: *dryRun, strict: *strict}
	if *table != "" {
		opts.tables = map[string]bool{}
		for _, name := range strings.Split(*table, ",") {
			opts.tables[strings.TrimSpace(name)] = true
		}
	}

	ctx := context.Background()

	src, err := openEndpoint(ctx, *from, *fromToken)
	if err != nil {
		fail("open source: %v", err)
	}
	defer func() { _ = src.Close() }()

	dst, err := openEndpoint(ctx, *to, *toToken)
	if err != nil {
		fail("open target: %v", err)
	}
	defer func() { _ = dst.Close() }()

	if err := run(ctx, src, dst, opts); err != nil {
		fail("%v", err)
	}
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
	os.Exit(1)
}

func openEndpoint(ctx context.Context, spec, token string) (*sql.DB, error) {
	if strings.HasPrefix(spec, "libsql://") || strings.HasPrefix(spec, "https://") {
		if token == "" {
			token = os.Getenv("TURSO_AUTH_TOKEN")
		}
		if token == "" {
			return nil, fmt.Errorf("%s needs a token (--from-token/--to-token or $TURSO_AUTH_TOKEN)", spec)
		}
		sep := "?"
		if strings.Contains(spec, "?") {
			sep = "&"
		}
		db, err := sql.Open("libsql", spec+sep+"authToken="+token)
		if err != nil {
			return nil, err
		}
		db.SetMaxOpenConns(1)

		return db, db.PingContext(ctx)
	}

	db, err := sql.Open("sqlite3", spec+"?_foreign_keys=0&_busy_timeout=5000")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	return db, db.PingContext(ctx)
}

func run(ctx context.Context, src, dst *sql.DB, opts options) error {
	plans, err := buildPlans(ctx, src, dst, opts)
	if err != nil {
		return err
	}

	fmt.Printf("%-32s %8s %8s %8s\n", "table", "insert", "same", "differs")

	var failures []failure
	var total stats
	for _, p := range plans {
		st, fails, err := mergeTable(ctx, src, dst, p, opts)
		if err != nil {
			return fmt.Errorf("merge %s: %w", p.table, err)
		}
		total.add(st)
		failures = append(failures, fails...)

		if st.inserted > 0 || st.diverged > 0 || st.failed > 0 {
			fmt.Printf("%-32s %8d %8d %8d\n", p.table, st.inserted, st.identical, st.diverged)
		}
	}
	fmt.Printf("%-32s %8d %8d %8d\n", "TOTAL", total.inserted, total.identical, total.diverged)

	if total.diverged > 0 && opts.onConflict == "skip" {
		fmt.Printf("\n%d rows share a key but differ; left untouched (--on-conflict=source takes the source's values)\n", total.diverged)
	}
	if opts.dryRun {
		fmt.Println("\ndry run: nothing written")
		return nil
	}

	reportFailures(failures)

	return checkIntegrity(ctx, dst)
}

// buildPlans pairs the tables both databases share and works out the key and
// payload columns for each.
func buildPlans(ctx context.Context, src, dst *sql.DB, opts options) ([]plan, error) {
	srcTables, err := tableNames(ctx, src)
	if err != nil {
		return nil, fmt.Errorf("list source tables: %w", err)
	}
	dstTables, err := tableNames(ctx, dst)
	if err != nil {
		return nil, fmt.Errorf("list target tables: %w", err)
	}

	present := map[string]bool{}
	for _, t := range dstTables {
		present[t] = true
	}

	var shared []string
	for _, t := range srcTables {
		if present[t] && !skipTables[t] {
			shared = append(shared, t)
		}
	}

	if opts.tables != nil {
		var filtered []string
		for _, t := range shared {
			if opts.tables[t] {
				filtered = append(filtered, t)
			}
		}
		if len(filtered) != len(opts.tables) {
			return nil, errors.New("--table names a table that is not in both databases")
		}
		shared = filtered
	}

	var plans []plan
	var blocked []string
	for _, t := range shared {
		p, missing, err := planTable(ctx, src, dst, t)
		if err != nil {
			return nil, fmt.Errorf("plan %s: %w", t, err)
		}
		for _, c := range missing {
			blocked = append(blocked, t+"."+c)
		}
		if p != nil {
			plans = append(plans, *p)
		}
	}
	if len(blocked) > 0 {
		return nil, fmt.Errorf("target requires columns the source cannot supply: %s", strings.Join(blocked, ", "))
	}

	return plans, nil
}

func reportFailures(failures []failure) {
	if len(failures) == 0 {
		return
	}

	fmt.Fprintf(os.Stderr, "\n%d rows could not be merged:\n", len(failures))
	for i, f := range failures {
		if i == 10 {
			fmt.Fprintf(os.Stderr, "  … %d more\n", len(failures)-10)
			break
		}
		fmt.Fprintf(os.Stderr, "  %-28s %-40s %s\n", f.table, f.key, f.reason)
	}
}

func tableNames(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}

	return out, rows.Err()
}

func tableColumns(ctx context.Context, db *sql.DB, table string) ([]column, error) {
	rows, err := db.QueryContext(ctx, "PRAGMA table_info("+quote(table)+")")
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []column
	for rows.Next() {
		var (
			cid     int
			c       column
			typ     string
			notNull int
			dflt    sql.NullString
		)
		if err := rows.Scan(&cid, &c.name, &typ, &notNull, &dflt, &c.pk); err != nil {
			return nil, err
		}
		c.notNull = notNull == 1
		c.hasDflt = dflt.Valid
		out = append(out, c)
	}

	return out, rows.Err()
}

func planTable(ctx context.Context, src, dst *sql.DB, table string) (*plan, []string, error) {
	dstCols, err := tableColumns(ctx, dst, table)
	if err != nil {
		return nil, nil, err
	}
	srcCols, err := tableColumns(ctx, src, table)
	if err != nil {
		return nil, nil, err
	}
	srcHas := map[string]bool{}
	for _, c := range srcCols {
		srcHas[c.name] = true
	}

	p := &plan{table: table}
	var missing, dropped []string
	dstHas := map[string]bool{}
	for _, c := range dstCols {
		dstHas[c.name] = true
		if srcHas[c.name] {
			p.shared = append(p.shared, c.name)
			continue
		}
		if c.notNull && !c.hasDflt && c.pk == 0 {
			missing = append(missing, c.name)
		}
	}
	for _, c := range srcCols {
		if !dstHas[c.name] {
			dropped = append(dropped, c.name)
		}
	}
	if len(dropped) > 0 {
		fmt.Fprintf(os.Stderr, "dropped columns in %s: %s\n", table, strings.Join(dropped, ", "))
	}
	if len(missing) > 0 || len(p.shared) == 0 {
		return nil, missing, nil
	}

	sort.Slice(dstCols, func(i, j int) bool { return dstCols[i].pk < dstCols[j].pk })
	for _, c := range dstCols {
		if c.pk > 0 && srcHas[c.name] {
			p.key = append(p.key, c.name)
		}
	}
	if len(p.key) == 0 {
		p.key = p.shared
	}
	for _, c := range p.shared {
		if !contains(p.key, c) {
			p.payload = append(p.payload, c)
		}
	}

	return p, nil, nil
}

func mergeTable(ctx context.Context, src, dst *sql.DB, p plan, opts options) (stats, []failure, error) {
	var st stats
	var failures []failure
	offset := 0

	for {
		page, err := readPage(ctx, src, p, offset)
		if err != nil {
			return st, failures, err
		}
		if len(page) == 0 {
			break
		}
		offset += len(page)

		pageStats, pageFailures, err := applyPage(ctx, dst, p, page, opts)
		st.add(pageStats)
		failures = append(failures, pageFailures...)
		if err != nil {
			return st, failures, err
		}
	}

	return st, failures, nil
}

func readPage(ctx context.Context, src *sql.DB, p plan, offset int) ([][]any, error) {
	rows, err := src.QueryContext(ctx,
		"SELECT "+quoted(p.shared)+" FROM "+quote(p.table)+
			" ORDER BY "+quoted(p.key)+" LIMIT ? OFFSET ?", pageSize, offset)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	return scanAll(rows, len(p.shared))
}

// applyPage inserts or updates one page inside a transaction of its own, so a
// failure costs a page rather than the whole table.
func applyPage(ctx context.Context, dst *sql.DB, p plan, page [][]any, opts options) (stats, []failure, error) {
	var st stats
	var failures []failure

	existing, err := fetchExisting(ctx, dst, p, page)
	if err != nil {
		return st, failures, err
	}

	tx, err := dst.BeginTx(ctx, nil)
	if err != nil {
		return st, failures, err
	}

	for _, row := range page {
		keyID := encodeKey(pick(row, p.shared, p.key))
		current, ok := existing[keyID]
		switch {
		case !ok:
			if opts.dryRun {
				st.inserted++
				continue
			}
			if err := insertRow(ctx, tx, p, row); err != nil {
				st.failed++
				failures = append(failures, failure{p.table, keyID, err.Error()})
				if opts.strict {
					_ = tx.Rollback()
					return st, failures, err
				}
				continue
			}
			st.inserted++
		case sameRow(current, row, p):
			st.identical++
		default:
			st.diverged++
			if opts.dryRun || opts.onConflict != "source" {
				continue
			}
			if err := updateRow(ctx, tx, p, row); err != nil {
				st.failed++
				failures = append(failures, failure{p.table, keyID, err.Error()})
				if opts.strict {
					_ = tx.Rollback()
					return st, failures, err
				}
			}
		}
	}

	if opts.dryRun {
		_ = tx.Rollback()
		return st, failures, nil
	}
	if err := tx.Commit(); err != nil {
		return st, failures, err
	}

	return st, failures, nil
}

// fetchExisting reads the target rows whose key matches any row on the page, so
// one round trip answers the whole page instead of one per row.
func fetchExisting(ctx context.Context, dst *sql.DB, p plan, page [][]any) (map[string][]any, error) {
	clauses := make([]string, 0, len(page))
	args := make([]any, 0, len(page)*len(p.key))
	for _, row := range page {
		parts := make([]string, 0, len(p.key))
		for _, k := range p.key {
			parts = append(parts, quote(k)+" IS ?")
			args = append(args, valueOf(row, p.shared, k))
		}
		clauses = append(clauses, "("+strings.Join(parts, " AND ")+")")
	}

	query := "SELECT " + quoted(p.shared) + " FROM " + quote(p.table) + " WHERE " + strings.Join(clauses, " OR ")
	rows, err := dst.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	found, err := scanAll(rows, len(p.shared))
	if err != nil {
		return nil, err
	}

	out := make(map[string][]any, len(found))
	for _, row := range found {
		out[encodeKey(pick(row, p.shared, p.key))] = row
	}

	return out, nil
}

func insertRow(ctx context.Context, tx *sql.Tx, p plan, row []any) error {
	stmt := "INSERT INTO " + quote(p.table) + " (" + quoted(p.shared) + ") VALUES (" +
		strings.TrimSuffix(strings.Repeat("?,", len(p.shared)), ",") + ")"
	_, err := tx.ExecContext(ctx, stmt, row...)

	return err
}

func updateRow(ctx context.Context, tx *sql.Tx, p plan, row []any) error {
	if len(p.payload) == 0 {
		return nil
	}

	set := make([]string, 0, len(p.payload))
	args := make([]any, 0, len(p.payload)+len(p.key))
	for _, c := range p.payload {
		set = append(set, quote(c)+" = ?")
		args = append(args, valueOf(row, p.shared, c))
	}
	where := make([]string, 0, len(p.key))
	for _, k := range p.key {
		where = append(where, quote(k)+" = ?")
		args = append(args, valueOf(row, p.shared, k))
	}

	_, err := tx.ExecContext(ctx,
		"UPDATE "+quote(p.table)+" SET "+strings.Join(set, ", ")+" WHERE "+strings.Join(where, " AND "),
		args...)

	return err
}

func checkIntegrity(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return fmt.Errorf("foreign_key_check: %w", err)
	}
	defer func() { _ = rows.Close() }()

	violations := 0
	for rows.Next() {
		violations++
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("foreign_key_check: %w", err)
	}

	var integrity string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&integrity); err != nil {
		return fmt.Errorf("integrity_check: %w", err)
	}

	fmt.Printf("\nintegrity_check: %s\n", integrity)
	fmt.Printf("foreign_key_check: %d violations\n", violations)
	if violations > 0 {
		return errors.New("foreign key violations after merge")
	}

	return nil
}

func scanAll(rows *sql.Rows, width int) ([][]any, error) {
	var out [][]any
	for rows.Next() {
		row := make([]any, width)
		ptrs := make([]any, width)
		for i := range row {
			ptrs[i] = &row[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		out = append(out, row)
	}

	return out, rows.Err()
}

func pick(row []any, cols, want []string) []any {
	out := make([]any, 0, len(want))
	for _, w := range want {
		out = append(out, valueOf(row, cols, w))
	}

	return out
}

func valueOf(row []any, cols []string, name string) any {
	for i, c := range cols {
		if c == name {
			return row[i]
		}
	}

	return nil
}

func sameRow(current, incoming []any, p plan) bool {
	for _, c := range p.payload {
		if encode(valueOf(current, p.shared, c)) != encode(valueOf(incoming, p.shared, c)) {
			return false
		}
	}

	return true
}

// encodeKey renders a key so it can be compared across drivers, which hand back
// different Go types for the same stored value.
func encodeKey(vals []any) string {
	parts := make([]string, len(vals))
	for i, v := range vals {
		parts[i] = encode(v)
	}

	return strings.Join(parts, "\x1f")
}

func encode(v any) string {
	switch x := v.(type) {
	case nil:
		return "n"
	case int64:
		return "i" + strconv.FormatInt(x, 10)
	case float64:
		return "f" + strconv.FormatFloat(x, 'g', -1, 64)
	case bool:
		return "b" + strconv.FormatBool(x)
	case []byte:
		return "y" + string(x)
	case string:
		return "s" + x
	case time.Time:
		return "t" + x.UTC().Format(time.RFC3339Nano)
	default:
		return fmt.Sprintf("?%v", x)
	}
}

func quote(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func quoted(names []string) string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = quote(n)
	}

	return strings.Join(out, ", ")
}

func contains(haystack []string, needle string) bool {
	for _, s := range haystack {
		if s == needle {
			return true
		}
	}

	return false
}
