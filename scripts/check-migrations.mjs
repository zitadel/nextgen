#!/usr/bin/env node
// Checks the Postgres migrations a change adds or edits against what a
// release needs when its migration runs while the previous server still
// serves (deploy/cloud/release/README.md, "Migrations"):
//
//   - a migration already on main never changes: staging and production
//     never run it again, so an edit leaves their schema behind the code;
//   - a new migration comes after every migration on main: goose refuses a
//     database that holds a newer one, so the release job would stop;
//   - a new migration only expands: dropping, renaming, retyping or
//     emptying what the running server reads, or a NOT NULL column it does
//     not write, breaks it. Such a "contract" step ships once production
//     runs code that no longer needs the old shape, and names that code's
//     commit: `-- contract: unused since <commit on main> <why>`;
//   - a new migration does not stall the running server behind its locks:
//     it starts with a non-zero lock_timeout when it alters an existing
//     table, builds indexes CONCURRENTLY, adds constraints NOT VALID (or
//     USING INDEX), rewrites no table and backfills nothing. A deliberate
//     exception says so with a `-- locks: <why it is fine>` line.
//
// The rules are regular expressions over the SQL, a tripwire for the usual
// mistakes, not a proof: a review still reads every migration.
//
//   node scripts/check-migrations.mjs --base <commit>
//       the migrations HEAD adds or edits since base (CI, pull requests)
//   node scripts/check-migrations.mjs --promotion <running> <next>
//       what a production release from <running> to <next> migrates, as
//       Markdown; fails when a contract step names a commit production
//       does not run yet (cloud-promote.yml)
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { basename } from "node:path";
import { pathToFileURL } from "node:url";

const migrationDir = "apps/api/internal/storage/dialect/postgres/migration/sql";

/** The Up half of a goose migration. */
function upSection(sql) {
  const up = sql.search(/^--\s*\+goose\s+Up\b/im);
  const down = sql.search(/^--\s*\+goose\s+Down\b/im);
  return sql.slice(Math.max(up, 0), down < 0 ? undefined : down);
}

/** The text a `-- <name>: <text>` marker gives, or "" without one. */
function marker(sql, name) {
  const m = new RegExp(`^[ \\t]*--[ \\t]*${name}:[ \\t]*(\\S.*)$`, "im").exec(sql);
  return m ? m[1].trim() : "";
}

/**
 * The commit a contract step's marker names
 * (`-- contract: unused since <commit> <why>`), or "".
 */
export function contractSince(sql) {
  const m = /^unused since ([0-9a-f]{7,40})\b/i.exec(marker(upSection(sql), "contract"));
  return m ? m[1].toLowerCase() : "";
}

function stripComments(sql) {
  return sql.replace(/\/\*[\s\S]*?\*\//g, " ").replace(/--[^\n]*/g, " ");
}

/**
 * Function and procedure bodies run when called, not when the migration
 * runs: they leave, a DO block's body stays.
 */
function stripRoutineBodies(code) {
  return code.replace(
    /\bCREATE\s+(?:OR\s+REPLACE\s+)?(?:FUNCTION|PROCEDURE)\b[\s\S]*?(\$\w*\$)[\s\S]*?\1/gi,
    "CREATE FUNCTION",
  );
}

function tableName(raw) {
  return raw.replace(/"/g, "").split(".").pop().toLowerCase();
}

// Functions whose value is fixed for the statement, so a DEFAULT built from
// them does not rewrite the table, and type names that take modifiers.
const stableDefaults = new Set([
  "now",
  "current_timestamp",
  "current_date",
  "current_time",
  "localtimestamp",
  "localtime",
  "transaction_timestamp",
  "varchar",
  "character",
  "char",
  "numeric",
  "decimal",
  "timestamp",
  "timestamptz",
  "time",
  "timetz",
  "interval",
  "bit",
  "varbit",
]);

/**
 * The rules a new migration breaks, as { kind: "contract" | "locks",
 * message } entries; a marker of that kind lifts its kind's findings. A
 * contract marker lifts them only when it names a commit.
 */
export function lintMigration(sql) {
  const up = upSection(sql);
  const code = stripRoutineBodies(stripComments(up));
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
  const statements = code
    .split(";")
    .map((raw) => raw.replace(/\s+/g, " ").trim())
    .filter(Boolean);

  // SET LOCAL lasts for goose's transaction around the migration; a
  // NO TRANSACTION migration has none, so only a plain SET holds there.
  // First, so nothing before it waits without one; not zero, which is none.
  const noTransaction = /^--\s*\+goose\s+NO\s+TRANSACTION\b/im.test(sql);
  const timeout = (
    noTransaction
      ? /^SET lock_timeout (?:=|TO) '?(\w+)'?$/i
      : /^SET (?:LOCAL )?lock_timeout (?:=|TO) '?(\w+)'?$/i
  ).exec(statements[0] ?? "");
  const lockTimeout = timeout !== null && !/^0+(?:ms|s|min)?$/i.test(timeout[1]);

  // Every rule looks anywhere in the statement, not only at its start: the
  // first statement of a DO block follows its BEGIN, an IF's follows THEN.
  for (const stmt of statements) {
    const short = stmt.length > 90 ? `${stmt.slice(0, 87)}...` : stmt;

    const alter = /\bALTER TABLE (?:IF EXISTS )?(?:ONLY )?([\w."]+)/i.exec(stmt);
    if (alter && existing(alter[1])) {
      const table = alter[1];
      if (!lockTimeout) {
        add(
          "locks",
          `ALTER TABLE on an existing table without a lock_timeout first: start the migration with SET LOCAL lock_timeout = '5s' (SET in a NO TRANSACTION one), so it fails instead of queueing every query behind it`,
        );
      }
      if (/\bSET NOT NULL\b/i.test(stmt)) {
        add(
          "locks",
          `SET NOT NULL scans ${table} under an exclusive lock: add CHECK (col IS NOT NULL) NOT VALID, VALIDATE it in a later migration, then SET NOT NULL`,
        );
      }
      if (
        /\bADD (?:CONSTRAINT [\w"]+ )?(?:CHECK|FOREIGN KEY)\b/i.test(stmt) &&
        !/\bNOT VALID\b/i.test(stmt)
      ) {
        add(
          "locks",
          `a constraint on ${table} without NOT VALID checks every row under the lock: add it NOT VALID, VALIDATE CONSTRAINT in a later migration`,
        );
      }
      if (
        /\bADD (?:CONSTRAINT [\w"]+ )?(?:UNIQUE|PRIMARY KEY)\b/i.test(stmt) &&
        !/\bUSING INDEX\b/i.test(stmt)
      ) {
        add(
          "locks",
          `a UNIQUE or PRIMARY KEY constraint on ${table} builds its index under an exclusive lock: CREATE UNIQUE INDEX CONCURRENTLY first, then ADD CONSTRAINT ... USING INDEX`,
        );
      }
      for (const col of stmt.split(/\bADD (?:COLUMN )?(?:IF NOT EXISTS )?(?=[\w"]+ )/i).slice(1)) {
        if (/^CONSTRAINT\b/i.test(col)) continue;
        const def = col.split(/,\s*(?:ADD|ALTER|DROP)\b/i)[0];
        const dflt =
          /\bDEFAULT\s+(.+?)(?:\s+(?:NOT NULL|NULL|CHECK|REFERENCES|UNIQUE|PRIMARY|CONSTRAINT|GENERATED)\b|$)/i.exec(
            def,
          );
        const volatile = dflt
          ? [...dflt[1].matchAll(/([a-z_][\w.]*)\s*\(/gi)].some(
              (m) => !stableDefaults.has(m[1].toLowerCase()),
            )
          : false;
        if (
          volatile ||
          /\b(?:SMALL|BIG)?SERIAL\b|\bGENERATED\b.*\b(?:STORED|IDENTITY)\b/i.test(def)
        ) {
          add(
            "locks",
            `a column whose value is computed per row rewrites ${table}: add it without the DEFAULT and fill it in a job`,
          );
        }
        if (/\bNOT NULL\b/i.test(def) && !dflt && !/\bGENERATED\b/i.test(def)) {
          add(
            "contract",
            `a NOT NULL column without a DEFAULT on ${table} fails the running server's inserts: give it a DEFAULT, or add it nullable and tighten it later`,
          );
        }
        if (/\b(?:UNIQUE|PRIMARY KEY)\b/i.test(def)) {
          add(
            "locks",
            `a UNIQUE or PRIMARY KEY column on ${table} builds its index under an exclusive lock: add the column, then CREATE UNIQUE INDEX CONCURRENTLY`,
          );
        }
      }
      if (/\bDROP COLUMN\b/i.test(stmt)) add("contract", `drops a column of ${table}: ${short}`);
      if (/\bALTER COLUMN [\w"]+ (?:SET DATA )?TYPE\b/i.test(stmt))
        add("contract", `retypes a column of ${table}: ${short}`);
    }
    if (/\bRENAME\b/i.test(stmt)) add("contract", `renames: ${short}`);
    // Also a table the migration creates again: the running server reads
    // the old one's shape.
    const drop =
      /\bDROP (TABLE|TYPE|VIEW|FUNCTION|SEQUENCE|SCHEMA)\b(?: IF EXISTS)? ([\w."]+)/i.exec(stmt);
    if (drop) add("contract", `drops ${drop[1].toLowerCase()} ${drop[2]}`);
    // Not a trigger's or a grant's "TRUNCATE ON <table>".
    const truncate = /\bTRUNCATE (?!ON\b)(?:TABLE )?(?:ONLY )?([\w."]+)/i.exec(stmt);
    if (truncate) add("contract", `empties ${truncate[1]}, which the running server reads`);

    const index =
      /\bCREATE (?:UNIQUE )?INDEX (?!CONCURRENTLY\b)(?:IF NOT EXISTS )?[\w"]* ?ON (?:ONLY )?([\w."]+)/i.exec(
        stmt,
      );
    if (index && existing(index[1])) {
      add(
        "locks",
        `an index on ${index[1]} built without CONCURRENTLY blocks its writes: use CREATE INDEX CONCURRENTLY in a -- +goose NO TRANSACTION migration`,
      );
    }
    for (const [, verb, table] of [
      ...stmt.matchAll(/\b(UPDATE) (?:ONLY )?([\w."]+)(?: (?:AS )?\w+)? SET\b/gi),
      ...stmt.matchAll(/\b(DELETE FROM) (?:ONLY )?([\w."]+)/gi),
    ]) {
      if (!existing(table)) continue;
      add(
        "locks",
        `${verb.toUpperCase()} ${table} in a migration locks its rows for the whole migration: backfill in batches from a job`,
      );
    }
  }

  const lifted = { contract: contractSince(sql) !== "", locks: marker(up, "locks") !== "" };
  const result = findings.filter((f) => !lifted[f.kind]);
  if (marker(up, "contract") && !lifted.contract) {
    result.push({
      kind: "contract",
      message: `a contract marker names the commit since which production's code no longer needs the old shape: "-- contract: unused since <commit> <why>"`,
    });
  }
  return result;
}

/** A migration file's version, the number before the first underscore. */
export function migrationVersion(path) {
  const m = /^(\d+)_/.exec(basename(path));
  return m ? Number(m[1]) : Number.NaN;
}

function git(...args) {
  return execFileSync("git", args, { encoding: "utf8" });
}

function isAncestor(commit, of) {
  try {
    execFileSync("git", ["merge-base", "--is-ancestor", commit, of], { stdio: "ignore" });
    return true;
  } catch {
    return false;
  }
}

/** Every problem in the migrations changed since base, one line each. */
function checkChanges(base, read = (path) => readFileSync(path, "utf8")) {
  const problems = [];
  const changes = git("diff", "--name-status", "--no-renames", `${base}...HEAD`, "--", migrationDir)
    .split("\n")
    .filter(Boolean)
    .map((line) => line.split("\t"));
  const mergeBase = git("merge-base", base, "HEAD").trim();
  const newest = Math.max(
    0,
    ...git("ls-tree", "--name-only", mergeBase, `${migrationDir}/`)
      .split("\n")
      .filter((p) => p.endsWith(".sql"))
      .map(migrationVersion)
      .filter((v) => !Number.isNaN(v)),
  );
  const added = new Map();
  for (const [status, path] of changes) {
    if (!path.endsWith(".sql")) continue;
    if (status !== "A") {
      problems.push(
        `${path}: already on main, so staging and production never run it again; leave it as it is and add a new migration`,
      );
      continue;
    }
    const version = migrationVersion(path);
    if (!(version > newest)) {
      problems.push(
        `${path}: main already holds migration ${newest}, and goose refuses a database that ran a newer one first; number it after ${newest}`,
      );
    } else if (added.has(version)) {
      problems.push(`${path}: ${added.get(version)} has the same version ${version}`);
    }
    added.set(version, path);
    const sql = read(path);
    for (const f of lintMigration(sql)) {
      const fix =
        f.kind === "contract"
          ? `-- contract: unused since <commit> <why>`
          : `-- locks: <why it is fine>`;
      problems.push(`${path}: ${f.message} (or say why it is safe with a "${fix}" line)`);
    }
    const since = contractSince(sql);
    if (since && !isAncestor(since, mergeBase)) {
      problems.push(
        `${path}: its contract marker names ${since}, which is not on main; name the commit on main since which nothing uses the old shape`,
      );
    }
  }
  return problems;
}

/**
 * What a production release from `running` to `next` migrates, as Markdown
 * lines, and the problems that refuse it: a contract step whose commit
 * production does not run yet. A rollback lists the migrations production
 * keeps, contract steps first.
 */
function promotion(running, next) {
  const lines = [];
  const problems = [];
  const added = (range) =>
    git("log", "--format=", "--name-only", "--diff-filter=A", ...range, "--", migrationDir)
      .split("\n")
      .filter((p) => p.endsWith(".sql"))
      .filter((p, i, all) => all.indexOf(p) === i)
      .sort();
  const contract = (commit, path) => {
    try {
      return contractSince(git("show", `${commit}:${path}`));
    } catch {
      return "";
    }
  };
  if (!running) {
    lines.push("Production's first release: the release job runs every migration.");
    return { lines, problems };
  }
  if (isAncestor(next, running)) {
    const kept = added([`${next}..${running}`]);
    lines.push(
      kept.length === 0
        ? "A rollback: production keeps no migration the older release lacks."
        : "A rollback: the release job does not run, and production keeps these migrations, which the older server runs beside:",
    );
    for (const p of kept) {
      const since = contract(running, p);
      lines.push(
        since
          ? `- \`${basename(p)}\` **contract step**: the older server may still use what it removed; deploy.sh refuses this rollback`
          : `- \`${basename(p)}\``,
      );
    }
    return { lines, problems };
  }
  const shipped = added([`${running}..${next}`]);
  if (shipped.length === 0) {
    lines.push("No new migrations.");
    return { lines, problems };
  }
  lines.push("Migrations the release job runs before the server rolls:");
  for (const p of shipped) {
    const since = contract(next, p);
    if (!since) {
      lines.push(`- \`${basename(p)}\``);
      continue;
    }
    const ready = isAncestor(since, running);
    lines.push(
      `- \`${basename(p)}\` **contract step**, safe once production runs ${since.slice(0, 12)}: ${ready ? "it does" : "**it does not yet**"}`,
    );
    if (!ready) {
      problems.push(
        `${basename(p)} removes what production's server may still use: promote a release that contains ${since} first`,
      );
    }
  }
  return { lines, problems };
}

function main(argv) {
  if (argv[0] === "--promotion" && argv.length === 3) {
    const { lines, problems } = promotion(argv[1], argv[2]);
    for (const l of lines) console.log(l);
    for (const p of problems) console.error(p);
    return problems.length > 0 ? 1 : 0;
  }
  const at = argv.indexOf("--base");
  const base = at >= 0 ? argv[at + 1] : "";
  if (!base) {
    console.error(
      "usage: check-migrations.mjs --base <commit> | --promotion <running commit or ''> <next commit>",
    );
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

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  process.exitCode = main(process.argv.slice(2));
}
