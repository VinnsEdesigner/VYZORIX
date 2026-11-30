#!/usr/bin/env python3
"""Merge the rows of one VyzoRiX database into another that is already in use.

Rows are matched by primary key (or by whole row when a table has no primary
key). A row whose key exists on both sides is never duplicated: it is either left
alone (default) or overwritten from the source (--on-conflict=source). Rows that
exist only in the source are inserted.

    python3 tooling/scripts/merge-db-data.py --into data/main.db --from data/other.db --dry-run
    python3 tooling/scripts/merge-db-data.py --into data/main.db --from data/other.db

Stop the API against the target before running this: the merge writes in one
transaction and the running process holds the WAL. The source is copied to a
temporary directory before it is read, so it is never opened.

Two databases built by the same code still disagree in ways a key match cannot
fix — the same email under two different user ids, the same token hash under two
different session ids. Those rows fail the target's UNIQUE indexes and are
reported per row rather than dropped. Resolve them by hand and rerun; the merge
is idempotent, so a second run only inserts what is still missing.

Exit codes: 0 nothing left to do, 1 usage error, 2 merged but with conflicts.
"""

from __future__ import annotations

import argparse
import os
import shutil
import sqlite3
import sys
import tempfile

# schema_migrations is per-database bookkeeping; sqlite_sequence is maintained by
# the engine; server_locks holds runtime leases that must not cross instances.
SKIP_TABLES = {"schema_migrations", "sqlite_sequence", "server_locks"}

REPORT_LIMIT = 10


def parse_args() -> argparse.Namespace:
    p = argparse.ArgumentParser(
        description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter
    )
    p.add_argument("--into", dest="target", required=True, help="database to merge into")
    p.add_argument("--from", dest="source", required=True, help="database to merge from")
    p.add_argument(
        "--on-conflict",
        choices=("skip", "source"),
        default="skip",
        help="what to do when both databases hold the same key (default: skip)",
    )
    p.add_argument("--table", action="append", metavar="NAME", help="only this table (repeatable)")
    p.add_argument("--dry-run", action="store_true", help="report the plan and change nothing")
    p.add_argument("--strict", action="store_true", help="stop at the first row that fails")
    return p.parse_args()


def quote(name: str) -> str:
    return '"%s"' % name.replace('"', '""')


def table_names(db: sqlite3.Connection, schema: str) -> list[str]:
    return [
        r[0]
        for r in db.execute(
            "SELECT name FROM %s.sqlite_master WHERE type='table' "
            "AND name NOT LIKE 'sqlite_%%' ORDER BY name" % schema
        )
    ]


def table_info(db: sqlite3.Connection, schema: str, table: str) -> list[tuple]:
    return list(db.execute("PRAGMA %s.table_info(%s)" % (schema, quote(table))))


def snapshot(source_path: str, workdir: str) -> str:
    stem = os.path.join(workdir, "source.db")
    for suffix in ("", "-wal", "-shm"):
        if os.path.exists(source_path + suffix):
            shutil.copy2(source_path + suffix, stem + suffix)
    return stem


def key_columns(info: list[tuple]) -> list[str]:
    pk = sorted((row[5], row[1]) for row in info if row[5])
    return [name for _idx, name in pk]


def key_match(left: str, right: str, key: list[str]) -> str:
    return " AND ".join(
        "%s.%s IS %s.%s" % (left, quote(c), right, quote(c)) for c in key
    )


def differs(alias_a: str, alias_b: str, cols: list[str]) -> str:
    return " OR ".join("%s.%s IS NOT %s.%s" % (alias_a, quote(c), alias_b, quote(c)) for c in cols)


def plan_table(db: sqlite3.Connection, table: str) -> dict | None:
    dst = table_info(db, "main", table)
    src_names = {row[1] for row in table_info(db, "src", table)}
    shared = [row[1] for row in dst if row[1] in src_names]

    key = [c for c in key_columns(dst) if c in src_names]
    if not key:
        # No usable primary key: fall back to whole-row identity, so a row is
        # only inserted when no identical row is already there.
        key = shared
    if not key:
        return None

    payload = [c for c in shared if c not in key]
    match = key_match("m", "s", key)

    missing = db.execute(
        "SELECT COUNT(*) FROM src.%s s WHERE NOT EXISTS "
        "(SELECT 1 FROM main.%s m WHERE %s)" % (quote(table), quote(table), match)
    ).fetchone()[0]

    divergent = 0
    if payload:
        divergent = db.execute(
            "SELECT COUNT(*) FROM src.%s s JOIN main.%s m ON %s WHERE %s"
            % (quote(table), quote(table), match, differs("m", "s", payload))
        ).fetchone()[0]

    present = db.execute("SELECT COUNT(*) FROM main.%s" % quote(table)).fetchone()[0]
    incoming = db.execute("SELECT COUNT(*) FROM src.%s" % quote(table)).fetchone()[0]

    return {
        "table": table,
        "key": key,
        "shared": shared,
        "payload": payload,
        "insert": missing,
        "divergent": divergent,
        "identical": incoming - missing - divergent,
        "present": present,
        "incoming": incoming,
        "match": match,
    }


def insert_rows(db: sqlite3.Connection, plan: dict, strict: bool) -> list[tuple]:
    """Insert the source rows the target is missing. Returns the rows that failed."""
    table = plan["table"]
    cols = ", ".join(quote(c) for c in plan["shared"])
    statement = "INSERT INTO main.%s (%s) SELECT %s FROM src.%s s WHERE NOT EXISTS " "(SELECT 1 FROM main.%s m WHERE %s)" % (
        quote(table),
        cols,
        cols,
        quote(table),
        quote(table),
        plan["match"],
    )

    try:
        db.execute(statement)
        return []
    except sqlite3.IntegrityError:
        # One bad row (a UNIQUE collision across the two id spaces) must not cost
        # the whole table, so retry row by row and attribute each failure.
        pass

    failures = []
    rows = db.execute(
        "SELECT %s FROM src.%s s WHERE NOT EXISTS (SELECT 1 FROM main.%s m WHERE %s)"
        % (", ".join(quote(c) for c in plan["shared"]), quote(table), quote(table), plan["match"])
    ).fetchall()

    for row in rows:
        values = dict(zip(plan["shared"], row))
        key = tuple(values[c] for c in plan["key"])
        try:
            db.execute(
                "INSERT INTO main.%s (%s) VALUES (%s)"
                % (quote(table), cols, ", ".join("?" * len(plan["shared"]))),
                row,
            )
        except sqlite3.IntegrityError as exc:
            if strict:
                raise
            failures.append((table, key, str(exc)))
    return failures


def overwrite_rows(db: sqlite3.Connection, plan: dict, strict: bool) -> list[tuple]:
    """Copy the source's values over rows whose key exists on both sides."""
    if not plan["payload"]:
        return []

    table = plan["table"]
    match = plan["match"]
    select = "SELECT %s FROM src.%s s JOIN main.%s m ON %s WHERE %s" % (
        ", ".join("s.%s" % quote(c) for c in plan["key"] + plan["payload"]),
        quote(table),
        quote(table),
        match,
        differs("m", "s", plan["payload"]),
    )

    failures = []
    for row in db.execute(select).fetchall():
        values = dict(zip(plan["key"] + plan["payload"], row))
        assignment = ", ".join("%s = ?" % quote(c) for c in plan["payload"])
        where = " AND ".join("%s = ?" % quote(c) for c in plan["key"])
        try:
            db.execute(
                "UPDATE main.%s SET %s WHERE %s" % (quote(table), assignment, where),
                [values[c] for c in plan["payload"]] + [values[c] for c in plan["key"]],
            )
        except sqlite3.IntegrityError as exc:
            if strict:
                raise
            failures.append((table, tuple(values[c] for c in plan["key"]), str(exc)))
    return failures


def main() -> int:
    args = parse_args()

    for path in (args.target, args.source):
        if not os.path.exists(path):
            print("error: no such database: %s" % path, file=sys.stderr)
            return 1

    workdir = tempfile.mkdtemp(prefix="vyzorix-merge-")
    try:
        source = snapshot(args.source, workdir)
        with sqlite3.connect(source) as db:
            db.execute("PRAGMA wal_checkpoint(TRUNCATE)")

        target = sqlite3.connect(args.target, isolation_level=None)
        target.execute("ATTACH DATABASE ? AS src", (source,))
        try:
            src_tables = table_names(target, "src")
            dst_tables = table_names(target, "main")
            shared = [t for t in src_tables if t in set(dst_tables) and t not in SKIP_TABLES]
            if args.table:
                wanted = set(args.table)
                unknown = wanted - set(shared)
                if unknown:
                    print("error: not in both databases: %s" % ", ".join(sorted(unknown)), file=sys.stderr)
                    return 1
                shared = [t for t in shared if t in wanted]

            plans = [p for p in (plan_table(target, t) for t in shared) if p]

            print("%-32s %8s %8s %8s %8s" % ("table", "insert", "same", "differs", "in target"))
            for p in plans:
                if p["insert"] or p["divergent"]:
                    print(
                        "%-32s %8d %8d %8d %8d"
                        % (p["table"], p["insert"], p["identical"], p["divergent"], p["present"])
                    )
            total_insert = sum(p["insert"] for p in plans)
            total_diff = sum(p["divergent"] for p in plans)
            print("%-32s %8d %8s %8d" % ("TOTAL", total_insert, "", total_diff))

            if total_diff and args.on_conflict == "skip":
                print(
                    "\n%d rows share a key but differ; left untouched "
                    "(pass --on-conflict=source to take the source's values)" % total_diff
                )

            if args.dry_run:
                print("\ndry run: nothing written")
                return 0

            failures: list[tuple] = []
            target.execute("PRAGMA foreign_keys = OFF")
            target.execute("BEGIN")
            for p in plans:
                target.execute("SAVEPOINT merge_table")
                try:
                    failures += insert_rows(target, p, args.strict)
                    if args.on_conflict == "source":
                        failures += overwrite_rows(target, p, args.strict)
                finally:
                    target.execute("RELEASE merge_table")
            target.execute("COMMIT")

            if failures:
                print("\n%d rows could not be merged:" % len(failures), file=sys.stderr)
                for table, key, message in failures[:REPORT_LIMIT]:
                    print("  %-28s %-46s %s" % (table, key, message), file=sys.stderr)
                if len(failures) > REPORT_LIMIT:
                    print("  … %d more" % (len(failures) - REPORT_LIMIT), file=sys.stderr)

            violations = list(target.execute("PRAGMA main.foreign_key_check"))
            integrity = target.execute("PRAGMA main.integrity_check").fetchone()[0]
            print("\nintegrity_check: %s" % integrity)
            print(
                "foreign_key_check: %s"
                % ("clean" if not violations else "%d violations" % len(violations))
            )
            for row in violations[:REPORT_LIMIT]:
                print("  %s" % (row,))

            clean = integrity == "ok" and not violations and not failures
            return 0 if clean else 2
        finally:
            target.close()
    finally:
        shutil.rmtree(workdir, ignore_errors=True)


if __name__ == "__main__":
    sys.exit(main())
