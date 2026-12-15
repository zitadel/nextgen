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
//     commit: `-- contract: unused since <commit on main> <why>`.
//
// The rules are regular expressions over the SQL, a tripwire for the usual
// mistakes, not a proof: a review still reads every migration. How long a
// migration holds its locks is not checked: the tables are small.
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

/**
 * The contract steps a new migration takes, one message each: what breaks
 * the server that still runs beside it. A contract marker that names a
 * commit lifts them.
 */
export function lintMigration(sql) {
  const up = upSection(sql);
  const code = stripRoutineBodies(stripComments(up));
  const created = new Set(
    [
      ...code.matchAll(/\bCREATE\s+(?:UNLOGGED\s+)?TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?([\w."]+)/gi),
    ].map((m) => tableName(m[1])),
  );
  const findings = new Set();
  const statements = code
    .split(";")
    .map((raw) => raw.replace(/\s+/g, " ").trim())
    .filter(Boolean);

  // Every rule looks anywhere in the statement, not only at its start: the
  // first statement of a DO block follows its BEGIN, an IF's follows THEN.
  for (const stmt of statements) {
    const short = stmt.length > 90 ? `${stmt.slice(0, 87)}...` : stmt;

    const alter = /\bALTER TABLE (?:IF EXISTS )?(?:ONLY )?([\w."]+)/i.exec(stmt);
    if (alter && !created.has(tableName(alter[1]))) {
      const table = alter[1];
      for (const col of stmt.split(/\bADD (?:COLUMN )?(?:IF NOT EXISTS )?(?=[\w"]+ )/i).slice(1)) {
        if (/^CONSTRAINT\b/i.test(col)) continue;
        const def = col.split(/,\s*(?:ADD|ALTER|DROP)\b/i)[0];
        if (/\bNOT NULL\b/i.test(def) && !/\b(?:DEFAULT|GENERATED)\b/i.test(def)) {
          findings.add(
            `a NOT NULL column without a DEFAULT on ${table} fails the running server's inserts: give it a DEFAULT, or add it nullable and tighten it later`,
          );
        }
      }
      if (/\bDROP COLUMN\b/i.test(stmt)) findings.add(`drops a column of ${table}: ${short}`);
      if (/\bALTER COLUMN [\w"]+ (?:SET DATA )?TYPE\b/i.test(stmt))
        findings.add(`retypes a column of ${table}: ${short}`);
    }
    if (/\bRENAME\b/i.test(stmt)) findings.add(`renames: ${short}`);
    // Also a table the migration creates again: the running server reads
    // the old one's shape.
    const drop =
      /\bDROP (TABLE|TYPE|VIEW|FUNCTION|SEQUENCE|SCHEMA)\b(?: IF EXISTS)? ([\w."]+)/i.exec(stmt);
    if (drop) findings.add(`drops ${drop[1].toLowerCase()} ${drop[2]}`);
    // Not a trigger's or a grant's "TRUNCATE ON <table>".
    const truncate = /\bTRUNCATE (?!ON\b)(?:TABLE )?(?:ONLY )?([\w."]+)/i.exec(stmt);
    if (truncate) findings.add(`empties ${truncate[1]}, which the running server reads`);
  }

  if (contractSince(sql)) return [];
  if (marker(up, "contract")) {
    findings.add(
      `a contract marker names the commit since which production's code no longer needs the old shape: "-- contract: unused since <commit> <why>"`,
    );
  }
  return [...findings];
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
    for (const message of lintMigration(sql)) {
      problems.push(
        `${path}: ${message} (or say why it is safe with a "-- contract: unused since <commit> <why>" line)`,
      );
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
