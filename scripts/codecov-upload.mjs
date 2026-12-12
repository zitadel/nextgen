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
import { access, glob, readdir, readFile, writeFile } from "node:fs/promises";
import { join, relative } from "node:path";
import { fileURLToPath } from "node:url";

import { isDirectRun, runCapture } from "./dev-process.mjs";

const CLI_VERSION = "v11.3.2";
// The GitHub release asset for this runner's architecture (cli.codecov.io
// has no versioned arm64 path): CI runs on x64, a run on an arm64 runner
// still finds its own.
const CLI_ASSETS = {
  arm64: {
    name: "codecovcli_linux_arm64",
    sha256: "a4b71cac685742e272e7cfd4a390cafc3736f57ebc3cf7ba2e24010f19c7f23f",
  },
  x64: {
    name: "codecovcli_linux",
    sha256: "8e1bfb71661378530f6ea21e82b414095899e565cbb4cf555c613064be17b973",
  },
};
const CLI_ASSET = CLI_ASSETS[process.arch];
const CLI_URL = CLI_ASSET
  ? `https://github.com/codecov/codecov-cli/releases/download/${CLI_VERSION}/${CLI_ASSET.name}`
  : undefined;
const CLI_SHA256 = CLI_ASSET?.sha256;

const LCOV = join("test-output", "vitest", "coverage", "lcov.info");
const GO_PROFILES = join("apps", "server", "test-output", "go");
const SKIP = new Set(["node_modules", ".git"]);
// Each upload spends about 7 s on Codecov's API calls, mostly waiting: one at a
// time, a full run's reports took 3.5 of the step's 4 minutes.
const UPLOADS_AT_ONCE = 6;
// The CLI reads GitHub's context and runs git. It needs none of the job's other
// credentials: TURBO_TOKEN, and the OIDC request URL and token, which mint
// tokens for any audience.
const CLI_ENV = /^(GITHUB_|RUNNER_|CI$|PATH$|HOME$|LANG$|LC_|TMPDIR$)/;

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
 * rejected promise on failure), a few at a time. A failed upload is a warning
 * and the others still go; the notification goes last, whatever failed, and
 * only if there was a report: a change that runs no `test` task (docs only)
 * leaves Codecov no commit to notify for.
 */
export async function uploadCoverage({ root, tmp, cli, warn }) {
  const uploads = await findReports(root);
  // Each server lane's profile (unit, sqlite, postgres) is the flag `server-<lane>`.
  const profiles = await Array.fromAsync(glob("*.out", { cwd: join(root, GO_PROFILES) }));
  for (const name of profiles.sort()) {
    const flag = `server-${name.slice(0, -".out".length)}`;
    const file = join(tmp, `${flag}.out`);
    await writeFile(file, goRepoPaths(await readFile(join(root, GO_PROFILES, name), "utf8")));
    uploads.push({ flag, file });
  }
  const failed = [];
  const queue = [...uploads];
  async function worker() {
    for (let next = queue.shift(); next; next = queue.shift()) {
      const { flag, file } = next;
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
  }
  await Promise.all(Array.from({ length: UPLOADS_AT_ONCE }, worker));
  if (uploads.length > 0) {
    await cli(["send-notifications", "--fail-on-error", "--git-service", "github"]);
  }
  return { uploaded: uploads.map(({ flag }) => flag), failed };
}

/** The environment the CLI runs with: GitHub's context and the upload token, no other secret. */
export function cliEnv(env, token) {
  const passed = Object.entries(env).filter(([key]) => CLI_ENV.test(key));
  return { ...Object.fromEntries(passed), CODECOV_TOKEN: token };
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
  if (!CLI_URL) throw new Error(`no Codecov CLI for linux/${process.arch}`);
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
    const env = cliEnv(process.env, token);
    const { uploaded, failed } = await uploadCoverage({
      root,
      tmp,
      // Captured and printed as one group per call: the uploads run side by
      // side, and their logs would interleave.
      cli: async (args) => {
        const title = args.includes("-F") ? args[args.indexOf("-F") + 1] : args[0];
        let output = "";
        try {
          const { stdout, stderr } = await runCapture(path, args, { cwd: root, env });
          output = stdout + stderr;
        } catch (error) {
          output = `${error.stdout ?? ""}${error.stderr ?? ""}`;
          throw error;
        } finally {
          console.log(`::group::codecov ${title}\n${output.trimEnd()}\n::endgroup::`);
        }
      },
      warn: (message) => console.log(`::warning::${message}`),
    });
    console.log(
      `Uploaded ${uploaded.length - failed.length} of ${uploaded.length} coverage reports.`,
    );
  } catch (error) {
    // The first line: the CLI's output is in its group above.
    const message = error instanceof Error ? error.message : String(error);
    console.log(`::error::${message.split("\n")[0]}`);
    process.exit(1);
  }
}
