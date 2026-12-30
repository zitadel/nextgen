#!/usr/bin/env node
// Runs the cells trial on Vercel (README.md): one project with a server per
// cell of cells.json. Needs the Vercel CLI signed in to the team; secrets
// reach it over stdin, never as arguments, and nothing here prints one.
//
//   node deploy/cloud/cells-vercel/trial.mjs setup [CELL...]  the project, and each cell's variables;
//                                                             asks for its two database URLs
//   node deploy/cloud/cells-vercel/trial.mjs deploy           the committed checkout, migrated and seeded
//   node deploy/cloud/cells-vercel/trial.mjs join CELL...     add cells on the platform, deploy their
//                                                             join tokens and start them
//
// Environment: TRIAL_PROJECT (cells-trial), VERCEL_TEAM_SLUG (zitadel),
// TRIAL_STATE_DIR (~/.zitadel/cloud/cells-vercel), which holds the root
// account's login and the master keys: keep it until the trial is deleted.
import { execFileSync, spawnSync } from "node:child_process";
import { randomBytes } from "node:crypto";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { homedir, tmpdir } from "node:os";
import { join } from "node:path";
import { createInterface } from "node:readline";
import { Writable } from "node:stream";
import { fileURLToPath } from "node:url";

import { bootstrapUserDocument } from "../../../packages/config/bootstrap-user.mjs";
import { signIn } from "../../cells/bootstrap.mjs";
import { render } from "./render.mjs";

const repo = fileURLToPath(new URL("../../../", import.meta.url));
const { cells } = JSON.parse(readFileSync(new URL("./urlmap.json", import.meta.url), "utf8"));
const platform = cells[0].id;
const project = process.env.TRIAL_PROJECT || "cells-trial";
const team = process.env.VERCEL_TEAM_SLUG || "zitadel";
const state = process.env.TRIAL_STATE_DIR || join(homedir(), ".zitadel/cloud/cells-vercel");
const varName = (cell, name) => `CELL_${cell.toUpperCase()}_${name}`;

/** The hosted cloud. The trial never writes to it, whatever TRIAL_PROJECT says. */
const PRODUCTION = ["cloud", "prj_Q14LQackYj9yn0zuNWrv8UT0Ggoc"];

/** What is wrong with a cell's database URLs, or "" when both can be used. */
export function urlProblem(pooled, direct) {
  const ports = { pooled: "6432", direct: "5432" };
  const hosts = [];
  for (const [kind, raw] of Object.entries({ pooled, direct })) {
    let url;
    try {
      url = new URL(raw);
    } catch {
      return `the ${kind} URL is not a URL`;
    }
    if (!/^postgres(ql)?:$/.test(url.protocol)) return `the ${kind} URL is not a postgres:// URL`;
    if (url.port !== ports[kind]) return `the ${kind} URL must name port ${ports[kind]}`;
    if (url.searchParams.get("sslmode") !== "verify-full")
      return `the ${kind} URL needs ?sslmode=verify-full&sslrootcert=system`;
    hosts.push(url.hostname + url.pathname);
  }
  return hosts[0] === hosts[1] ? "" : "the two URLs name different databases";
}

/** The variables of one cell, minted once and kept in the state directory. */
export function cellVariables(cell, dir = state) {
  mkdirSync(dir, { recursive: true, mode: 0o700 });
  const kept = join(dir, `${cell}.json`);
  if (!existsSync(kept)) {
    const key = { kty: "oct", alg: "A256KW", use: "enc", k: randomBytes(32).toString("base64url") };
    const secret = {
      MASTER_KEY_ID: `cells-trial-${cell}`,
      MASTER_KEY_PEM_B64: Buffer.from(JSON.stringify(key)).toString("base64"),
    };
    if (cell === platform) {
      const login = {
        email: "admin@zitadel.com",
        password: randomBytes(24).toString("base64url"),
        user_id: "user_platformadmin",
      };
      writeFileSync(join(dir, "admin.json"), `${JSON.stringify(login, null, 2)}\n`, {
        mode: 0o600,
      });
      const document = bootstrapUserDocument({
        ...login,
        project_id: "proj_platform",
        schema_url: "https://zitadel.com/schemas/v1/default-human-user.json",
      });
      secret.BOOTSTRAP_ADMIN_USER_JSON_B64 = Buffer.from(JSON.stringify(document)).toString(
        "base64",
      );
    }
    writeFileSync(kept, `${JSON.stringify(secret, null, 2)}\n`, { mode: 0o600 });
  }
  const { jurisdiction } = cells.find((c) => c.id === cell);
  return {
    ...JSON.parse(readFileSync(kept, "utf8")),
    NEXTGEN_ROLE: cell === platform ? "platform" : "cell",
    ...(cell === platform ? { NEXTGEN_CELL_JURISDICTION: jurisdiction } : {}),
  };
}

function vercel(args, options = {}) {
  const run = spawnSync("npx", ["--yes", "vercel@64.5.0", ...args, "--scope", team], {
    encoding: "utf8",
    stdio: [options.input === undefined ? "ignore" : "pipe", "pipe", "inherit"],
    ...options,
  });
  if (run.status !== 0) throw new Error(`vercel ${args.slice(0, 2).join(" ")} failed`);
  return run.stdout.trim();
}

function setVariable(name, value, type = "secret") {
  vercel(
    ["env", "add", name, "production", "--force", "--yes", "--type", type, "--project", project],
    {
      input: value,
    },
  );
}

/** Asks for a value at the terminal without echoing it. */
async function askSecret(question) {
  if (!process.stdin.isTTY)
    throw new Error("setup asks for the database URLs: run it at a terminal");
  process.stdout.write(question);
  const silent = new Writable({ write: (_chunk, _encoding, done) => done() });
  const terminal = createInterface({ input: process.stdin, output: silent, terminal: true });
  const value = await new Promise((resolve) => terminal.question("", resolve));
  terminal.close();
  process.stdout.write("\n");
  return value.trim();
}

function projectNames() {
  const { projects } = JSON.parse(
    vercel(["project", "ls", "--json", "--filter", project, "--limit", "100"]),
  );
  return projects.map(({ name }) => name);
}

async function setup(ids) {
  const urls = {};
  for (const id of ids) {
    const pooled = await askSecret(`${id}: pooled database URL (port 6432): `);
    const direct = await askSecret(`${id}: direct database URL (port 5432): `);
    const problem = urlProblem(pooled, direct);
    if (problem) throw new Error(`${id}: ${problem}`);
    urls[id] = { CLOUD_DATABASE_URL: pooled, CLOUD_MIGRATOR_DATABASE_URL: direct };
  }
  if (!projectNames().includes(project)) vercel(["project", "add", project]);
  // The launcher refuses to migrate a production database from another branch.
  setVariable("CLOUD_PRODUCTION_BRANCH", branch(), "config");
  setVariable("ENABLE_EXPERIMENTAL_COREPACK", "1", "config");
  if (ids.includes(platform)) setVariable("CRON_SECRET", randomBytes(32).toString("hex"));
  for (const id of ids) {
    for (const [name, value] of Object.entries({ ...urls[id], ...cellVariables(id) })) {
      const plain = name.startsWith("NEXTGEN_") || name === "MASTER_KEY_ID";
      setVariable(varName(id, name), value, plain ? "config" : "secret");
    }
    console.log(`${id}: variables set on ${project}`);
  }
}

const git = (...args) => execFileSync("git", args, { cwd: repo, encoding: "utf8" }).trim();
const branch = () => git("rev-parse", "--abbrev-ref", "HEAD");

/** Deploys the committed checkout with the trial's vercel.json in place of the cloud's. */
function deploy() {
  const dir = mkdtempSync(join(tmpdir(), "cells-trial-"));
  try {
    const archive = execFileSync("git", ["archive", "HEAD"], { cwd: repo, maxBuffer: 2 ** 30 });
    execFileSync("tar", ["-x", "-C", dir], { input: archive });
    writeFileSync(join(dir, "vercel.json"), JSON.stringify(render(branch()), null, 2));
    const url = vercel(["deploy", "--prod", "--yes", "--cwd", dir, "--project", project]);
    console.log(`deployed ${url}`);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

/**
 * The trial's public origin, chosen as VERCEL_PROJECT_PRODUCTION_URL is, which
 * the servers take theirs from: the shortest custom domain, or the shortest
 * vercel.app one of a project without any.
 */
export function publicOrigin(domains) {
  const custom = domains.filter((domain) => !domain.endsWith(".vercel.app"));
  const [shortest] = (custom.length ? custom : domains).toSorted((a, b) => a.length - b.length);
  if (!shortest) throw new Error(`${project} has no production deployment yet: run deploy first`);
  return `https://${shortest}`;
}

function origin() {
  const { targets } = JSON.parse(vercel(["api", `/v9/projects/${project}`]));
  return publicOrigin(targets?.production?.alias ?? []);
}

async function residencies(at) {
  const response = await fetch(`${at}/api/v1/platform/residencies`, { redirect: "manual" });
  if (response.status === 401 || response.status === 302) {
    throw new Error(`${at} is behind Vercel's Deployment Protection (README.md, "The address")`);
  }
  if (!response.ok) throw new Error(`${at} answered ${response.status} for its residencies`);
  return (await response.json()).residencies.map(({ id }) => id);
}

/** A join token is shown once and lasts 15 minutes, so the build that carries it runs at once. */
async function joinCells(ids) {
  const at = origin();
  const active = await residencies(at);
  const waiting = ids.filter((id) => !active.includes(id));
  if (waiting.length === 0) return console.log(`${ids.join(", ")}: joined already`);
  const login = JSON.parse(readFileSync(join(state, "admin.json"), "utf8"));
  const session = await signIn(login, { url: at, origin: at });
  for (const id of waiting) {
    const { jurisdiction } = cells.find((c) => c.id === id);
    const { join_token } = await session.call("POST", "/api/v1/platform/cells", {
      id,
      jurisdiction,
      url: at,
    });
    setVariable(varName(id, "NEXTGEN_CELL_JOIN_TOKEN"), join_token);
  }
  deploy();
  // A cell joins when its server first starts, which its first request does.
  for (let attempt = 0; attempt < 30; attempt += 1) {
    await Promise.all(
      waiting.map((id) => fetch(`${at}/api/v1/projects/proj_${id}_start`).catch(() => {})),
    );
    const joined = await residencies(at);
    if (waiting.every((id) => joined.includes(id))) {
      return console.log(`${waiting.join(", ")}: joined. Residencies: ${joined.join(", ")}`);
    }
    await new Promise((resolve) => setTimeout(resolve, 5000));
  }
  throw new Error(`${waiting.join(", ")} did not join: see the services' logs on Vercel`);
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const [step, ...ids] = process.argv.slice(2);
  const known = ids.every((id) => cells.some((c) => c.id === id));
  const usage = "usage: trial.mjs setup [CELL...] | deploy | join CELL...";
  try {
    if (PRODUCTION.includes(project)) throw new Error("TRIAL_PROJECT names the hosted cloud");
    if (!known) throw new Error(`cells are ${cells.map((c) => c.id).join(", ")}`);
    if (step === "setup") await setup(ids.length ? ids : cells.map((c) => c.id));
    else if (step === "deploy") deploy();
    else if (step === "join" && ids.length && !ids.includes(platform)) await joinCells(ids);
    else throw new Error(usage);
  } catch (error) {
    console.error(`trial: ${error.message}`);
    process.exit(1);
  }
}
