/**
 * Tests for the rules `check-migrations.mjs` holds a new Postgres migration
 * to (Vitest, no database): what a migration that runs beside the previous
 * server may do, and the markers that lift a rule.
 */
import assert from "node:assert/strict";
import { test } from "vitest";

import { lintMigration } from "./check-migrations.mjs";

const kinds = (sql) => lintMigration(sql).map((f) => f.kind);
const up = (body, down = "") => `-- +goose Up\n${body}\n-- +goose Down\n${down}\n`;

test("a new table, its indexes and a nullable column on it pass", () => {
  assert.deepEqual(
    kinds(
      up(`CREATE TABLE zitadel_nextgen.things (id TEXT PRIMARY KEY, name TEXT);
CREATE INDEX idx_things_name ON zitadel_nextgen.things (name);
ALTER TABLE zitadel_nextgen.things ADD COLUMN note TEXT NOT NULL DEFAULT '';`),
    ),
    [],
  );
});

test("the Down half is not checked", () => {
  assert.deepEqual(kinds(up("SELECT 1;", "DROP TABLE zitadel_nextgen.things;")), []);
});

test("ALTER TABLE on an existing table needs a lock_timeout", () => {
  const alter = "ALTER TABLE zitadel_nextgen.users ADD COLUMN nickname TEXT;";
  assert.deepEqual(kinds(up(alter)), ["locks"]);
  assert.deepEqual(kinds(up(`SET LOCAL lock_timeout = '5s';\n${alter}`)), []);
});

test("a NO TRANSACTION migration needs a plain SET: SET LOCAL holds for a transaction only", () => {
  const alter = "ALTER TABLE zitadel_nextgen.users ADD COLUMN nickname TEXT;";
  const noTx = (body) => `-- +goose NO TRANSACTION\n${up(body)}`;
  assert.deepEqual(kinds(noTx(`SET LOCAL lock_timeout = '5s';\n${alter}`)), ["locks"]);
  assert.deepEqual(kinds(noTx(`SET lock_timeout = '5s';\n${alter}`)), []);
});

test("dropping, renaming or retyping what the running server reads is a contract step", () => {
  const timeout = "SET LOCAL lock_timeout = '5s';\n";
  for (const stmt of [
    "ALTER TABLE zitadel_nextgen.users DROP COLUMN nickname;",
    "ALTER TABLE zitadel_nextgen.users RENAME COLUMN nickname TO handle;",
    "ALTER TABLE zitadel_nextgen.users ALTER COLUMN nickname TYPE VARCHAR(40);",
    "DROP TABLE IF EXISTS zitadel_nextgen.things;",
    "DROP TYPE zitadel_nextgen.thing_states;",
  ]) {
    assert.deepEqual(kinds(up(timeout + stmt)), ["contract"], stmt);
    assert.deepEqual(
      kinds(up(`${timeout}-- contract: nothing reads it since 0.12\n${stmt}`)),
      [],
      stmt,
    );
  }
});

test("a table dropped and created again is still a contract step", () => {
  assert.deepEqual(
    kinds(up("DROP TABLE zitadel_nextgen.things;\nCREATE TABLE zitadel_nextgen.things (id TEXT);")),
    ["contract"],
  );
});

test("statements that hold strong locks on an existing table", () => {
  const timeout = "SET LOCAL lock_timeout = '5s';\n";
  for (const stmt of [
    "CREATE INDEX idx_users_nickname ON zitadel_nextgen.users (nickname);",
    "CREATE UNIQUE INDEX IF NOT EXISTS uq_users_nickname ON zitadel_nextgen.users (nickname);",
    "ALTER TABLE zitadel_nextgen.users ALTER COLUMN nickname SET NOT NULL;",
    "ALTER TABLE zitadel_nextgen.users ADD CONSTRAINT chk_nickname CHECK (nickname <> '');",
    "ALTER TABLE zitadel_nextgen.users ADD COLUMN token UUID DEFAULT gen_random_uuid();",
    "UPDATE zitadel_nextgen.users SET nickname = '';",
    "DELETE FROM zitadel_nextgen.sessions WHERE expires_at < now();",
  ]) {
    assert.deepEqual(kinds(up(timeout + stmt)), ["locks"], stmt);
    assert.deepEqual(
      kinds(up(`${timeout}-- locks: the table holds a handful of rows\n${stmt}`)),
      [],
      stmt,
    );
  }
});

test("the online forms pass", () => {
  assert.deepEqual(
    kinds(
      `-- +goose NO TRANSACTION\n${up(`CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_users_nickname ON zitadel_nextgen.users (nickname);`)}`,
    ),
    [],
  );
  assert.deepEqual(
    kinds(
      up(`SET LOCAL lock_timeout = '5s';
ALTER TABLE zitadel_nextgen.users ADD CONSTRAINT chk_nickname CHECK (nickname IS NOT NULL) NOT VALID;
ALTER TABLE zitadel_nextgen.users ADD COLUMN created TIMESTAMPTZ NOT NULL DEFAULT now();`),
    ),
    [],
  );
});

test("a marker needs a reason, and comments are not statements", () => {
  const sql = up(
    "SET LOCAL lock_timeout = '5s';\n-- contract:\n-- DROP TABLE zitadel_nextgen.old;\nALTER TABLE zitadel_nextgen.users DROP COLUMN nickname;",
  );
  assert.deepEqual(kinds(sql), ["contract"]);
});
