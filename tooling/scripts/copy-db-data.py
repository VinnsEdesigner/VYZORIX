#!/usr/bin/env python3
"""Copy every row from one VyzoRiX database into another, matching tables by name.

The schema is never copied: the target keeps whatever its migration chain built,
and rows are inserted into the columns the two databases share. That is what makes
this usable to move an older database onto a schema the current code produces.

    python3 tooling/scripts/copy-db-data.py --from data/permissions-dev.db --to data/new.db

The source is copied to a temporary directory before it is read, so the original
file (and its WAL) is never touched.

Exit codes: 0 success, 1 usage error, 2 the copy was refused or failed.
"""

from __future__ import annotations

import argparse
import os
import shutil
import sqlite3
import sys
import tempfile

# SQLite's own bookkeeping. The ledger is rebuilt by the target's migrations and
# sqlite_sequence is maintained by the engine as rows are inserted.
#
# server_locks holds runtime leases: a row copied from another instance would look
# like a held lock to the scheduler until it expired, so it is never carried over.
SKIP_TABLES = {"schema_migrations", "sqlite_sequence", "server_locks"}


def parse_args() -> argparse.Namespace:
    p = argparse.ArgumentParser(
        description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter
    )
    p.add_argument("--from", dest="source", required=True, help="database to read rows from")
    p.add_argument("--to", dest="target", required=True, help="database to write rows into")
    p.add_argument("--dry-run", action="store_true", help="report the plan and change nothing")
    p.add_argument("--force", action="store_true", help="copy even if target tables hold rows")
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
    """Copy the database and its WAL into workdir so the original is never opened."""
    stem = os.path.join(workdir, "source.db")
    for suffix in ("", "-wal", "-shm"):
        if os.path.exists(source_path + suffix):
            shutil.copy2(source_path + suffix, stem + suffix)
    return stem


def main() -> int:
    args = parse_args()

    for path in (args.source, args.target):
        if not os.path.exists(path):
            print("error: no such database: %s" % path, file=sys.stderr)
            return 1

    workdir = tempfile.mkdtemp(prefix="vyzorix-copy-")
    try:
        source = snapshot(args.source, workdir)

        # Fold the copied WAL in so a plain ATTACH sees every row.
        with sqlite3.connect(source) as db:
            db.execute("PRAGMA wal_checkpoint(TRUNCATE)")

        target = sqlite3.connect(args.target)
        target.execute("ATTACH DATABASE ? AS src", (source,))
        try:
            src_tables = table_names(target, "src")
            dst_tables = table_names(target, "main")

            only_src = sorted(set(src_tables) - set(dst_tables) - SKIP_TABLES)
            only_dst = sorted(set(dst_tables) - set(src_tables) - SKIP_TABLES)
            shared = [t for t in src_tables if t in set(dst_tables) and t not in SKIP_TABLES]

            if only_src:
                print("skipped (absent from target): %s" % ", ".join(only_src), file=sys.stderr)
            if only_dst:
                print("left empty (absent from source): %s" % ", ".join(only_dst), file=sys.stderr)

            plan = []
            blocking = []

            for t in shared:
                dst_cols = table_info(target, "main", t)
                src_names = {c[1] for c in table_info(target, "src", t)}
                common = [c[1] for c in dst_cols if c[1] in src_names]
                dropped = sorted(src_names - {c[1] for c in dst_cols})

                for _cid, name, _typ, notnull, dflt, pk in dst_cols:
                    if name not in src_names and notnull and dflt is None and pk == 0:
                        blocking.append("%s.%s is NOT NULL with no default" % (t, name))

                if dropped:
                    print("dropped columns in %s: %s" % (t, ", ".join(dropped)), file=sys.stderr)

                rows = target.execute("SELECT COUNT(*) FROM src.%s" % quote(t)).fetchone()[0]
                plan.append((t, common, dropped, rows))

            if blocking:
                print("error: the target requires values the source cannot supply:", file=sys.stderr)
                for item in blocking:
                    print("  " + item, file=sys.stderr)
                return 2

            populated = [
                t
                for t, _, _, _ in plan
                if target.execute("SELECT COUNT(*) FROM main.%s" % quote(t)).fetchone()[0] > 0
            ]
            if populated and not args.force:
                print("error: target already has rows in: %s" % ", ".join(populated), file=sys.stderr)
                print("       use a freshly migrated database, or pass --force to merge", file=sys.stderr)
                return 2

            total = sum(n for _, _, _, n in plan)
            print("%-32s %8s  %s" % ("table", "rows", "columns dropped"))
            for t, _common, dropped, n in plan:
                print("%-32s %8d  %s" % (t, n, ", ".join(dropped) or "-"))
            print("%-32s %8d" % ("TOTAL", total))

            if args.dry_run:
                print("\ndry run: nothing written")
                return 0

            target.execute("PRAGMA foreign_keys = OFF")
            target.execute("BEGIN")
            for t, common, _dropped, _n in plan:
                if not common:
                    continue
                collist = ", ".join(quote(c) for c in common)
                target.execute(
                    "INSERT INTO main.%s (%s) SELECT %s FROM src.%s"
                    % (quote(t), collist, collist, quote(t))
                )
            target.execute("COMMIT")

            violations = list(target.execute("PRAGMA main.foreign_key_check"))
            integrity = target.execute("PRAGMA main.integrity_check").fetchone()[0]
            print("\nintegrity_check: %s" % integrity)
            print(
                "foreign_key_check: %s"
                % ("clean" if not violations else "%d violations" % len(violations))
            )
            for row in violations[:10]:
                print("  %s" % (row,))

            return 0 if integrity == "ok" and not violations else 2
        finally:
            target.close()
    finally:
        shutil.rmtree(workdir, ignore_errors=True)


if __name__ == "__main__":
    sys.exit(main())
