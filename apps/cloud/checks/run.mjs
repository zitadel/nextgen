#!/usr/bin/env node
// The cloud's login checks (README.md): `zitadel check` on the platform
// project's sign-in as the cloud deploys it, the .zitadel/ folder beside this
// file. With TURBO_SCM_BASE, as CI sets it to the pull request's base, people
// sign up under the base's sign-in first and must still get in under the
// change and after a revert.
import { spawnSync } from "node:child_process";
import { join, relative } from "node:path";
import { fileURLToPath } from "node:url";

const here = fileURLToPath(new URL(".", import.meta.url));
const root = join(here, "..", "..", "..");

// Checks a change to the cloud's sign-in means to break, by id, as
// `zitadel check --accept` takes them, such as `signup:password` for a cloud
// that closes sign-up. Promise what the cloud does instead in
// .zitadel/checks.json, so the next change cannot undo it unnoticed.
const accepted = [];

/** Runs git in the repository and answers whether it succeeded. */
function git(...args) {
  return spawnSync("git", ["-C", root, ...args], { stdio: "ignore" }).status === 0;
}

const args = ["check"];
const base = process.env.TURBO_SCM_BASE;
if (base) {
  // Turbo caches the result under the value, not under the commit a branch
  // names today. It sets TURBO_HASH for the tasks it runs.
  if (process.env.TURBO_HASH && !/^[0-9a-f]{40,64}$/.test(base)) {
    console.error(
      `TURBO_SCM_BASE is ${base}, which can move while turbo replays the result it cached for it. Give the commit: TURBO_SCM_BASE=$(git rev-parse ${base})`,
    );
    process.exit(1);
  }
  if (!git("cat-file", "-e", `${base}^{commit}`)) {
    console.error(
      `TURBO_SCM_BASE names ${base}, which this checkout does not have: fetch it first.`,
    );
    process.exit(1);
  }
  if (git("cat-file", "-e", `${base}:${relative(root, join(here, ".zitadel"))}`)) {
    args.push("--baseline", `git:${base}`, "--revert");
  } else {
    console.log(`${base} has no cloud sign-in to compare with: checking the change on its own.`);
  }
}
for (const id of accepted) {
  args.push("--accept", id);
}

const result = spawnSync(process.execPath, [join(root, "apps/cli/bin/run.js"), ...args], {
  cwd: here,
  stdio: "inherit",
  env: {
    ...process.env,
    // The repository's own server build, which turbo builds first. The
    // server `check` starts reads none of the NEXTGEN_* settings and runs
    // without its console, so the build needs none.
    ZITADEL_SERVER_BINARY: process.env.ZITADEL_SERVER_BINARY ?? join(root, "dist/server/nextgen"),
  },
});
process.exit(result.status ?? 1);
