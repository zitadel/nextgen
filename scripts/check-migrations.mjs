#!/usr/bin/env node
// Checks the Postgres migrations a change adds or edits against what a
// release needs when its migration runs while the previous server still
// serves (deploy/cloud/release/README.md, "Migrations"):
//
//   - a migration already on main never changes: staging and production
//     never run it again, so an edit leaves their schema behind the code;
//   - a new migration only expands: dropping, renaming or retyping what the
//     running server reads breaks it. Such a "contract" step ships once
//     production runs code that no longer uses it, and says so with a
//     `-- contract: <why it is safe now>` line;
//   - a new migration does not stall the running server behind its locks:
//     ALTER TABLE on an existing table sets a lock_timeout, an index on an
//     existing table is built CONCURRENTLY, a constraint is added NOT VALID,
//     no column is filled by a table rewrite or a backfill. A deliberate
//     exception says so with a `-- locks: <why it is fine>` line.
//
//   node scripts/check-migrations.mjs --base <commit>
//
// CI runs it on pull requests and merge groups against their base.
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { pathToFileURL } from "node:url";

const migrationDir = "apps/api/internal/storage/dialect/postgres/migration/sql";

/** The Up half of a goose migration. */
function upSection(sql) {
  const up = sql.search(/^--\s*\+goose\s+Up\b/im);
  const down = sql.search(/^--\s*\+goose\s+Down\b/im);
  return sql.slice(Math.max(up, 0), down < 0 ? undefined : down);
}

/** The reason a `-- <name>: <reason>` marker gives, or "" without one. */
function marker(sql, name) {
  const m = new RegExp(`^[ \\t]*--[ \\t]*${name}:[ \\t]*(\\S.*)$`, "im").exec(sql);
  return m ? m[1].trim() : "";
}

function stripComments(sql) {
  return sql.replace(/\/\*[\s\S]*?\*\//g, " ").replace(/--[^\n]*/g, " ");
}

function tableName(raw) {
  return raw.replace(/"/g, "").split(".").pop().toLowerCase();
}

/**
 * The rules a new migration breaks, as { kind: "contract" | "locks",
 * message } entries; a marker of that kind lifts its kind's findings.
 */
export function lintMigration(sql) {
  const up = upSection(sql);
  const code = stripComments(up);
  const created = new Set(
    [
      ...code.matchAll(/\bCREATE\s+(?:UNLOGGED\s+)?TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?([\w."]+)/gi),
    ].map((m) => tableName(m[1])),
  );
  const existing = (name) => !created.has(tableName(name));
  const findings = [];
  const add = (kind, message) => {
    if (!findings.some((f) => f.message === message)) findings.push({ kind, message });
  };
  // SET LOCAL lasts for goose's transaction around the migration; a
  // NO TRANSACTION migration has none, so only a plain SET holds there.
  const noTransaction = /^--\s*\+goose\s+NO\s+TRANSACTION\b/im.test(sql);
  const lockTimeout = (
    noTransaction ? /\bSET\s+lock_timeout\b/i : /\bSET\s+(?:LOCAL\s+)?lock_timeout\b/i
  ).test(code);

  for (const raw of code.split(";")) {
    const stmt = raw.replace(/\s+/g, " ").trim();
    if (!stmt) continue;
    const short = stmt.length > 90 ? `${stmt.slice(0, 87)}...` : stmt;

    const alter = /^ALTER TABLE (?:IF EXISTS )?(?:ONLY )?([\w."]+)/i.exec(stmt);
    if (alter && existing(alter[1])) {
      if (!lockTimeout) {
        add(
          "locks",
          `ALTER TABLE on an existing table without a lock_timeout: start the migration with SET LOCAL lock_timeout = '5s' (SET in a NO TRANSACTION one), so it fails instead of queueing every query behind it`,
        );
      }
      if (/\bSET NOT NULL\b/i.test(stmt)) {
        add(
          "locks",
          `SET NOT NULL scans ${alter[1]} under an exclusive lock: add CHECK (col IS NOT NULL) NOT VALID, VALIDATE it in a later migration, then SET NOT NULL`,
        );
      }
      if (
        /\bADD (?:CONSTRAINT [\w"]+ )?(?:CHECK|FOREIGN KEY)\b/i.test(stmt) &&
        !/\bNOT VALID\b/i.test(stmt)
      ) {
        add(
          "locks",
          `a constraint on ${alter[1]} without NOT VALID checks every row under the lock: add it NOT VALID, VALIDATE CONSTRAINT in a later migration`,
        );
      }
      if (
        /\bADD COLUMN\b[^,]*\bDEFAULT\s+(?:gen_random_uuid|uuid_generate_v4|clock_timestamp|random|timeofday)\s*\(/i.test(
          stmt,
        )
      ) {
        add(
          "locks",
          `a volatile DEFAULT rewrites ${alter[1]}: add the column without it and fill it in a job`,
        );
      }
      if (/\bDROP COLUMN\b/i.test(stmt)) add("contract", `drops a column of ${alter[1]}: ${short}`);
      if (/\bALTER COLUMN [\w"]+ (?:SET DATA )?TYPE\b/i.test(stmt))
        add("contract", `retypes a column of ${alter[1]}: ${short}`);
    }
    if (/\bRENAME\b/i.test(stmt)) add("contract", `renames: ${short}`);
    // Also a table the migration creates again: the running server reads
    // the old one's shape.
    const drop =
      /^DROP (TABLE|TYPE|VIEW|FUNCTION|SEQUENCE|SCHEMA)\b(?: IF EXISTS)? ([\w."]+)/i.exec(stmt);
    if (drop) add("contract", `drops ${drop[1].toLowerCase()} ${drop[2]}`);

    const index =
      /^CREATE (?:UNIQUE )?INDEX (?!CONCURRENTLY\b)(?:IF NOT EXISTS )?[\w"]* ?ON (?:ONLY )?([\w."]+)/i.exec(
        stmt,
      );
    if (index && existing(index[1])) {
      add(
        "locks",
        `an index on ${index[1]} built without CONCURRENTLY blocks its writes: use CREATE INDEX CONCURRENTLY in a -- +goose NO TRANSACTION migration`,
      );
    }
    const write = /^(UPDATE|DELETE FROM) (?:ONLY )?([\w."]+)/i.exec(stmt);
    if (write && existing(write[2])) {
      add(
        "locks",
        `${write[1].toUpperCase()} ${write[2]} in a migration locks its rows for the whole migration: backfill in batches from a job`,
      );
    }
  }

  const lifted = { contract: marker(up, "contract"), locks: marker(up, "locks") };
  return findings.filter((f) => !lifted[f.kind]);
}

function git(...args) {
  return execFileSync("git", args, { encoding: "utf8" });
}

/** Every problem in the migrations changed since base, one line each. */
function checkChanges(base, read = (path) => readFileSync(path, "utf8")) {
  const problems = [];
  const changes = git("diff", "--name-status", "--no-renames", `${base}...HEAD`, "--", migrationDir)
    .split("\n")
    .filter(Boolean)
    .map((line) => line.split("\t"));
  for (const [status, path] of changes) {
    if (!path.endsWith(".sql")) continue;
    if (status !== "A") {
      problems.push(
        `${path}: already on main, so staging and production never run it again; leave it as it is and add a new migration`,
      );
      continue;
    }
    for (const f of lintMigration(read(path))) {
      problems.push(
        `${path}: ${f.message} (or say why it is safe with a "-- ${f.kind}: <reason>" line)`,
      );
    }
  }
  return problems;
}

function main(argv) {
  const at = argv.indexOf("--base");
  const base = at >= 0 ? argv[at + 1] : "";
  if (!base) {
    console.error("usage: check-migrations.mjs --base <commit>");
    return 64;
  }
  const problems = checkChanges(base);
  for (const p of problems) console.error(p);
  if (problems.length > 0) {
    console.error(
      `\n${problems.length} migration problem(s); the rules: deploy/cloud/release/README.md#migrations`,
    );
    return 1;
  }
  console.log("migrations: nothing to check, or every change follows the rules");
  return 0;
}

if (import.meta.url === pathToFileURL(process.argv[1]).href) {
  process.exitCode = main(process.argv.slice(2));
}
