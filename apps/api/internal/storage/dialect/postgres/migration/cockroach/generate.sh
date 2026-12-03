#!/usr/bin/env bash
# Regenerates baseline.sql, the CockroachDB starting point for the nextgen
# schema (CockroachDB POC). It needs a Postgres that has run every migration,
# for example after the Postgres integration tests:
#
#   PG_DSN=postgres://postgres:postgres@localhost:5432/postgres ./generate.sh
#
# The dump is schema plus the rows migrations seed (the system authz catalog),
# passed through transform.py for the few DDL forms CockroachDB rejects.
set -euo pipefail
cd "$(dirname "$0")"
: "${PG_DSN:?set PG_DSN to a migrated Postgres}"
tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT
pg_dump "$PG_DSN" --schema-only --no-owner --no-privileges --schema=zitadel_nextgen > "$tmp"
pg_dump "$PG_DSN" --data-only --column-inserts --schema=zitadel_nextgen \
  --exclude-table=zitadel_nextgen.goose_db_version >> "$tmp"
python3 transform.py "$tmp" baseline.sql
echo "wrote baseline.sql ($(grep -c ';$' baseline.sql) statements)"
