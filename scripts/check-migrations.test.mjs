/**
 * Tests for the rules `check-migrations.mjs` holds a new Postgres migration
 * to (Vitest, no database): what a migration that runs beside the previous
 * server may do, and the markers that lift a rule.
 */
import assert from "node:assert/strict";
import { test } from "vitest";

import { contractSince, lintMigration, migrationVersion } from "./check-migrations.mjs";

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
      kinds(up(`${timeout}-- contract: unused since 4f1c0a9e2b7d nothing reads it\n${stmt}`)),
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
    "ALTER TABLE zitadel_nextgen.users ADD COLUMN token UUID DEFAULT uuidv7();",
    "ALTER TABLE zitadel_nextgen.users ADD COLUMN seq BIGSERIAL;",
    "ALTER TABLE zitadel_nextgen.users ADD CONSTRAINT uq_nickname UNIQUE (nickname);",
    "ALTER TABLE zitadel_nextgen.users ADD COLUMN handle TEXT UNIQUE;",
    "UPDATE zitadel_nextgen.users SET nickname = '';",
    "UPDATE zitadel_nextgen.users u SET nickname = '' WHERE u.id = '1';",
    "WITH old AS (SELECT id FROM zitadel_nextgen.users) UPDATE zitadel_nextgen.users SET nickname = '';",
    "DO $$ BEGIN UPDATE zitadel_nextgen.users SET nickname = ''; END $$;",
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

test("a contract marker names the commit since which nothing uses the old shape", () => {
  const drop =
    "SET LOCAL lock_timeout = '5s';\nALTER TABLE zitadel_nextgen.users DROP COLUMN nickname;";
  const unnamed = lintMigration(up(`-- contract: nothing reads it any more\n${drop}`));
  assert.deepEqual(
    unnamed.map((f) => f.kind),
    ["contract", "contract"],
  );
  assert.match(unnamed[1].message, /unused since <commit>/);
  const named = up(`-- contract: unused since 4F1C0A9E2B7D since the profile rewrite\n${drop}`);
  assert.deepEqual(kinds(named), []);
  assert.equal(contractSince(named), "4f1c0a9e2b7d");
  assert.equal(contractSince(up(drop)), "");
});

test("what breaks the running server's writes or empties its data is a contract step", () => {
  const timeout = "SET LOCAL lock_timeout = '5s';\n";
  for (const stmt of [
    "ALTER TABLE zitadel_nextgen.users ADD COLUMN locale TEXT NOT NULL;",
    "TRUNCATE zitadel_nextgen.sessions;",
  ]) {
    assert.deepEqual(kinds(up(timeout + stmt)), ["contract"], stmt);
  }
});

test("a statement inside a DO block is checked like any other", () => {
  const timeout = "SET LOCAL lock_timeout = '5s';\n";
  const block = (body) => `DO $$\nBEGIN\n  ${body}\nEND\n$$;`;
  for (const stmt of [
    "ALTER TABLE zitadel_nextgen.users DROP COLUMN nickname;",
    "IF true THEN DROP TABLE zitadel_nextgen.sessions; END IF;",
    "TRUNCATE zitadel_nextgen.sessions;",
  ]) {
    assert.deepEqual(kinds(up(timeout + block(stmt))), ["contract"], stmt);
  }
  assert.deepEqual(
    kinds(up(block("CREATE INDEX idx_users_name ON zitadel_nextgen.users (name);"))),
    ["locks"],
  );
  // A trigger on TRUNCATE empties nothing.
  assert.deepEqual(
    kinds(
      up(
        "CREATE TRIGGER t BEFORE TRUNCATE ON zitadel_nextgen.users EXECUTE FUNCTION zitadel_nextgen.refuse();",
      ),
    ),
    [],
  );
});

test("the lock_timeout comes first and is not zero", () => {
  const alter = "ALTER TABLE zitadel_nextgen.users ADD COLUMN nickname TEXT;";
  assert.deepEqual(kinds(up(`${alter}\nSET LOCAL lock_timeout = '5s';`)), ["locks"]);
  assert.deepEqual(kinds(up(`SET LOCAL lock_timeout = 0;\n${alter}`)), ["locks"]);
  assert.deepEqual(kinds(up(`SET LOCAL lock_timeout TO '3s';\n${alter}`)), []);
});

test("stable defaults, casts and statements inside a function body pass", () => {
  assert.deepEqual(
    kinds(
      up(`SET LOCAL lock_timeout = '5s';
ALTER TABLE zitadel_nextgen.users ADD COLUMN tags JSONB NOT NULL DEFAULT '{}'::jsonb, ADD COLUMN code VARCHAR(8) DEFAULT 'x'::varchar(8);
CREATE OR REPLACE FUNCTION zitadel_nextgen.touch() RETURNS trigger AS $$
BEGIN
  UPDATE zitadel_nextgen.users SET nickname = NEW.nickname;
  RETURN NEW;
END
$$ LANGUAGE plpgsql;
ALTER TABLE zitadel_nextgen.users ADD CONSTRAINT fk_team FOREIGN KEY (team_id) REFERENCES zitadel_nextgen.teams (id) ON UPDATE SET NULL ON DELETE CASCADE NOT VALID;`),
    ),
    [],
  );
});

test("a migration's version is the number its file name starts with", () => {
  assert.equal(migrationVersion("apps/api/x/sql/000076_add_things.sql"), 76);
  assert.ok(Number.isNaN(migrationVersion("apps/api/x/sql/add_things.sql")));
});
