/**
 * Tests for the rules `check-migrations.mjs` holds a new Postgres migration
 * to (Vitest, no database): what a migration that runs beside the previous
 * server may do, and the marker that lifts a rule.
 */
import assert from "node:assert/strict";
import { test } from "vitest";

import { contractSince, lintMigration, migrationVersion } from "./check-migrations.mjs";

const count = (sql) => lintMigration(sql).length;
const up = (body, down = "") => `-- +goose Up\n${body}\n-- +goose Down\n${down}\n`;

test("what only adds passes: a table, an index, a column with a default, a constraint", () => {
  assert.equal(
    count(
      up(`CREATE TABLE zitadel_nextgen.things (id TEXT PRIMARY KEY, name TEXT NOT NULL);
ALTER TABLE zitadel_nextgen.things ADD COLUMN note TEXT NOT NULL;
CREATE INDEX idx_users_nickname ON zitadel_nextgen.users (nickname);
ALTER TABLE zitadel_nextgen.users ADD COLUMN nickname TEXT, ADD COLUMN tags JSONB NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE zitadel_nextgen.users ADD CONSTRAINT chk_nickname CHECK (nickname IS NOT NULL);
UPDATE zitadel_nextgen.users SET nickname = '';`),
    ),
    0,
  );
});

test("the Down half is not checked", () => {
  assert.equal(count(up("SELECT 1;", "DROP TABLE zitadel_nextgen.things;")), 0);
});

test("dropping, renaming or retyping what the running server reads is a contract step", () => {
  for (const stmt of [
    "ALTER TABLE zitadel_nextgen.users DROP COLUMN nickname;",
    "ALTER TABLE zitadel_nextgen.users RENAME COLUMN nickname TO handle;",
    "ALTER TABLE zitadel_nextgen.users ALTER COLUMN nickname TYPE VARCHAR(40);",
    "DROP TABLE IF EXISTS zitadel_nextgen.things;",
    "DROP TYPE zitadel_nextgen.thing_states;",
  ]) {
    assert.equal(count(up(stmt)), 1, stmt);
    assert.equal(
      count(up(`-- contract: unused since 4f1c0a9e2b7d nothing reads it\n${stmt}`)),
      0,
      stmt,
    );
  }
});

test("a table dropped and created again is still a contract step", () => {
  assert.equal(
    count(up("DROP TABLE zitadel_nextgen.things;\nCREATE TABLE zitadel_nextgen.things (id TEXT);")),
    1,
  );
});

test("a marker needs a reason, and comments are not statements", () => {
  const sql = up(
    "-- contract:\n-- DROP TABLE zitadel_nextgen.old;\nALTER TABLE zitadel_nextgen.users DROP COLUMN nickname;",
  );
  assert.equal(count(sql), 1);
});

test("a contract marker names the commit since which nothing uses the old shape", () => {
  const drop = "ALTER TABLE zitadel_nextgen.users DROP COLUMN nickname;";
  const unnamed = lintMigration(up(`-- contract: nothing reads it any more\n${drop}`));
  assert.equal(unnamed.length, 2);
  assert.match(unnamed[1], /unused since <commit>/);
  const named = up(`-- contract: unused since 4F1C0A9E2B7D since the profile rewrite\n${drop}`);
  assert.equal(count(named), 0);
  assert.equal(contractSince(named), "4f1c0a9e2b7d");
  assert.equal(contractSince(up(drop)), "");
});

test("what breaks the running server's writes or empties its data is a contract step", () => {
  for (const stmt of [
    "ALTER TABLE zitadel_nextgen.users ADD COLUMN locale TEXT NOT NULL;",
    "TRUNCATE zitadel_nextgen.sessions;",
  ]) {
    assert.equal(count(up(stmt)), 1, stmt);
  }
});

test("a statement inside a DO block is checked, one inside a function body is not", () => {
  const block = (body) => `DO $$\nBEGIN\n  ${body}\nEND\n$$;`;
  for (const stmt of [
    "ALTER TABLE zitadel_nextgen.users DROP COLUMN nickname;",
    "IF true THEN DROP TABLE zitadel_nextgen.sessions; END IF;",
    "TRUNCATE zitadel_nextgen.sessions;",
  ]) {
    assert.equal(count(up(block(stmt))), 1, stmt);
  }
  // A function's body runs when it is called, and a trigger on TRUNCATE
  // empties nothing.
  assert.equal(
    count(
      up(`CREATE OR REPLACE FUNCTION zitadel_nextgen.sweep() RETURNS trigger AS $$
BEGIN
  TRUNCATE zitadel_nextgen.sessions;
  RETURN NEW;
END
$$ LANGUAGE plpgsql;
CREATE TRIGGER t BEFORE TRUNCATE ON zitadel_nextgen.users EXECUTE FUNCTION zitadel_nextgen.sweep();`),
    ),
    0,
  );
});

test("a migration's version is the number its file name starts with", () => {
  assert.equal(migrationVersion("apps/api/x/sql/000076_add_things.sql"), 76);
  assert.ok(Number.isNaN(migrationVersion("apps/api/x/sql/add_things.sql")));
});
