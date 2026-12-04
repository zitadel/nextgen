#!/usr/bin/env node
// Uploads each tested package's coverage report to Codecov as a flag of its
// own (codecov.yml says how the flags combine), then sends the notification
// that codecov.yml's `manual_trigger` holds back until the last upload.
// ci.yml runs it after the `ci` script, in a step that never fails the check.
//
// Reads ACTIONS_ID_TOKEN_REQUEST_URL and ACTIONS_ID_TOKEN_REQUEST_TOKEN (the
// job's OIDC token: the repository is public, so there is no upload token) and
// RUNNER_TEMP. Imports only Node built-ins.
import { createHash } from "node:crypto";
import { access, readdir, readFile, writeFile } from "node:fs/promises";
import { join, relative } from "node:path";
import { fileURLToPath } from "node:url";

import { isDirectRun, run } from "./dev-process.mjs";

const CLI_VERSION = "v11.3.2";
// The GitHub release asset: cli.codecov.io has no versioned arm64 path.
const CLI_URL = `https://github.com/codecov/codecov-cli/releases/download/${CLI_VERSION}/codecovcli_linux_arm64`;
const CLI_SHA256 = "a4b71cac685742e272e7cfd4a390cafc3736f57ebc3cf7ba2e24010f19c7f23f";

const LCOV = join("test-output", "vitest", "coverage", "lcov.info");
const GO_PROFILE = join("apps", "server", "test-output", "go", "unit.out");
const SKIP = new Set(["node_modules", ".git"]);

async function exists(path) {
  try {
    await access(path);
    return true;
  } catch {
    return false;
  }
}

/**
 * Every package under root with a Vitest lcov report, sorted by path. The flag
 * is the package's name without the scope (the root's is `source`).
 */
export async function findReports(root) {
  const reports = [];
  async function walk(dir) {
    const entries = await readdir(dir, { withFileTypes: true });
    const report = join(dir, LCOV);
    if (entries.some((entry) => entry.name === "package.json") && (await exists(report))) {
      const { name } = JSON.parse(await readFile(join(dir, "package.json"), "utf8"));
      if (name)
        reports.push({ flag: name.replace(/^@zitadel\//, ""), file: relative(root, report) });
    }
    for (const entry of entries) {
      if (entry.isDirectory() && !SKIP.has(entry.name)) await walk(join(dir, entry.name));
    }
  }
  await walk(root);
  return reports.sort((a, b) => a.file.localeCompare(b.file));
}

/** Go names files by import path; Codecov needs them repo-relative. */
export function goRepoPaths(profile) {
  return profile.replace(/^github\.com\/zitadel\/nextgen\//gm, "apps/api/");
}

/**
 * Uploads every report through `cli` (the Codecov CLI's arguments in, a
 * rejected promise on failure). A failed upload is a warning and the others
 * still go; the notification goes last, whatever failed.
 */
export async function uploadCoverage({ root, tmp, cli, warn }) {
  const uploads = await findReports(root);
  let profile;
  try {
    profile = await readFile(join(root, GO_PROFILE), "utf8");
  } catch (error) {
    if (error.code !== "ENOENT") throw error;
  }
  if (profile !== undefined) {
    const file = join(tmp, "server-unit.out");
    await writeFile(file, goRepoPaths(profile));
    uploads.push({ flag: "server-unit", file });
  }
  const failed = [];
  for (const { flag, file } of uploads) {
    try {
      // The CLI exits 0 on an API error unless told otherwise, and `noop`
      // skips its gcov, Xcode and coverage.py scans, which find nothing here.
      await cli([
        "upload-process",
        "--fail-on-error",
        "--git-service",
        "github",
        "--disable-search",
        "--plugin",
        "noop",
        "-F",
        flag,
        "-f",
        file,
      ]);
    } catch {
      failed.push(flag);
      warn(`The coverage upload of ${flag} failed`);
    }
  }
  await cli(["send-notifications", "--fail-on-error", "--git-service", "github"]);
  return { uploaded: uploads.map(({ flag }) => flag), failed };
}

/** The job's OIDC token for Codecov. A fork's pull request gets none. */
export async function oidcToken(env, fetchImpl = fetch) {
  const { ACTIONS_ID_TOKEN_REQUEST_URL: url, ACTIONS_ID_TOKEN_REQUEST_TOKEN: bearer } = env;
  if (!url || !bearer)
    throw new Error("No OIDC token for Codecov: the job needs `id-token: write`");
  const request = new URL(url);
  request.searchParams.set("audience", "https://codecov.io");
  const response = await fetchImpl(request, { headers: { authorization: `bearer ${bearer}` } });
  if (!response.ok) throw new Error(`The OIDC token request failed with HTTP ${response.status}`);
  const { value } = await response.json();
  if (!value) throw new Error("The OIDC token response has no token");
  return value;
}

/** Downloads the pinned Codecov CLI into dir and checks its SHA-256. */
async function downloadCli(dir) {
  const response = await fetch(CLI_URL);
  if (!response.ok) throw new Error(`${CLI_URL} answered HTTP ${response.status}`);
  const bytes = Buffer.from(await response.arrayBuffer());
  const sum = createHash("sha256").update(bytes).digest("hex");
  if (sum !== CLI_SHA256) throw new Error(`${CLI_URL} has SHA-256 ${sum}, not ${CLI_SHA256}`);
  const path = join(dir, "codecov");
  await writeFile(path, bytes, { mode: 0o755 });
  return path;
}

if (isDirectRun(import.meta.url)) {
  try {
    const tmp = process.env.RUNNER_TEMP;
    if (!tmp) throw new Error("RUNNER_TEMP must be set");
    const token = await oidcToken(process.env);
    console.log(`::add-mask::${token}`);
    const path = await downloadCli(tmp);
    const root = fileURLToPath(new URL("..", import.meta.url));
    const env = { ...process.env, CODECOV_TOKEN: token };
    const { uploaded, failed } = await uploadCoverage({
      root,
      tmp,
      cli: (args) => run(path, args, { cwd: root, env }),
      warn: (message) => console.log(`::warning::${message}`),
    });
    console.log(
      `Uploaded ${uploaded.length - failed.length} of ${uploaded.length} coverage reports.`,
    );
  } catch (error) {
    console.log(`::error::${error instanceof Error ? error.message : String(error)}`);
    process.exit(1);
  }
}
