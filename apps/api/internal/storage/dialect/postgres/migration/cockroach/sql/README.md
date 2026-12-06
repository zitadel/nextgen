# CockroachDB migrations after the baseline

The CockroachDB schema starts from `../baseline_regional.sql` (or `../baseline.sql`
without regions), which stands for every goose version up to
`cockroachBaselineVersion` (cockroach_migrations.go). Every later version must say
what it does on CockroachDB, or the build and the tests fail:

- a file here with the same name as the Postgres one (`000069_foo.sql`), or
- the line `-- crdb: same` in the Postgres file, when it runs unchanged on CockroachDB.

A file here holds one schema change and starts with `-- +goose NO TRANSACTION`:
CockroachDB commits an open transaction before a schema change
(`autocommit_before_ddl`), so a goose transaction would not make several
statements atomic. Use `IF NOT EXISTS` / `IF EXISTS`, so a deploy that lost its
session can run it again.

A table's locality and region column are part of its `CREATE TABLE`, and never
change on a table that serves: no `SET LOCALITY`, `ALTER PRIMARY KEY` or
region-typed `ADD COLUMN` on an existing table. Such a change waits on every SQL
pod of every region and rewrites the table. Make a new table instead.
