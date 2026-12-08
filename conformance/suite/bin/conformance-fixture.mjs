#!/usr/bin/env node
// Generates a conformance fixture the way a customer gets the app, and checks
// that the committed one is still what the CLI's scaffolding produces.
//
//   conformance-fixture generate   rewrite the fixture in the current directory
//   conformance-fixture check      regenerate into a temp dir and diff; exit 1 on drift
//
// Both run the built CLI's `setup` (which runs the framework's own generator
// at the version the CLI pins) in an empty temp directory, against a server
// booted on the fixture's `generatePort`, then normalize the result (below).
import { execFileSync, spawnSync } from "node:child_process";
import { mkdir, mkdtemp, readFile, rm, unlink, writeFile } from "node:fs/promises";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";

import { bootLocalServer } from "@zitadel/testing";

const require = createRequire(import.meta.url);
const workspaceRoot = join(import.meta.dirname, "..", "..", "..");
const cliBin = join(dirname(require.resolve("@zitadel/cli/package.json")), "bin", "run.js");

/** Files a fixture carries beside the generated app: the lane's own. */
const HARNESS_FILES = new Set(["playwright.config.mts", "conformance.spec.ts", "turbo.json"]);

/**
 * What setup leaves in the app that the fixture does not commit, for every
 * framework, beyond what the app's own `.gitignore` leaves out (`appFiles`):
 * install output; the secret and the env files that hold it, whether or not
 * the app ignores them; the CLI's own state, which the app never reads
 * (`zitadel.json`, `.zitadel/`); the docs setup writes for a person; the
 * MCP client's configuration it writes for an agent (`.mcp.json`), which
 * names the server setup ran against and not the one the lane serves; and
 * editor and package-manager settings, which pnpm and the workspace own.
 */
const DROPPED_DIRS = ["node_modules", ".zitadel", ".vscode"];
const DROPPED_FILES = new Set([
  "package-lock.json",
  ".npmrc",
  ".editorconfig",
  "zitadel.json",
  "AGENTS.md",
  "README.md",
  ".mcp.json",
]);

/**
 * Tooling that costs installs or moves another package's resolution, with
 * its config files. Nothing a fixture keeps loads it (only the generated
 * scripts it drops, `lint`, `build`, `preview` and `test`, or an editor).
 * Kept, it installs packages nothing in the lane runs, which pnpm also hands
 * other workspace packages as their optional peers. Test tooling the catalog
 * holds (`vitest`, `jsdom`) costs neither and stays, with its files. Add a
 * name here when a generator writes another; a fixture has no list of its own.
 */
const UNLOADED_DEPENDENCIES = new Set([
  "@eslint/js",
  "eslint",
  "eslint-config-next",
  "eslint-plugin-qwik",
  "globals",
  "oxlint",
  "prettier",
  "serve",
  "typescript-eslint",
  "typescript-plugin-css-modules",
]);
const UNLOADED_FILES = new Set([
  "eslint.config.js",
  "eslint.config.mjs",
  ".oxlintrc.json",
  ".prettierignore",
  ".prettierrc",
]);

function isDropped(path) {
  const [first] = path.split("/");
  if (DROPPED_DIRS.includes(first)) return true;
  if (DROPPED_FILES.has(path) || UNLOADED_FILES.has(path)) return true;
  return first.startsWith(".env") && path !== ".env.example";
}

/**
 * The generated scripts the fixture keeps: `dev`, which the lane runs, and
 * the generator's own type-check as `typecheck`, which compiles the pages
 * setup wrote against the SDK's types. That is a `check` script where the
 * generator writes one (sv), else the build-mode type-check its `build`
 * starts with (create-vite's `tsc -b`, or `vue-tsc -b` for a template with
 * single-file components), else create-qwik's `build.types`.
 */
function keptScripts(scripts) {
  const kept = {};
  if (scripts.dev) kept.dev = scripts.dev;
  const buildCheck = (scripts.build ?? "").match(/^(\S*tsc) -b(?=\s|$)/);
  if (scripts.check) {
    kept.typecheck = scripts.check;
  } else if (buildCheck) {
    kept.typecheck = `${buildCheck[1]} -b`;
  } else if (scripts["build.types"]) {
    kept.typecheck = scripts["build.types"];
  }
  return kept;
}

async function main() {
  const mode = process.argv[2];
  if (mode !== "generate" && mode !== "check") {
    throw new Error("usage: conformance-fixture <generate|check>");
  }
  const fixtureDir = process.cwd();
  const manifest = JSON.parse(await readFile(join(fixtureDir, "package.json"), "utf8"));
  const settings = manifest.conformance;
  if (!settings) throw new Error(`${fixtureDir}/package.json has no "conformance" field`);

  // A generator its pin does not fix (it reads a template from GitHub or asks
  // npm for `latest`) can drift with no change here: its fixture's check runs
  // only where CONFORMANCE_UNPINNED is true, the nightly run (ci.yml).
  if (mode === "check" && settings.generatorPinned === false) {
    if (process.env.CONFORMANCE_UNPINNED !== "true") {
      console.log(`${manifest.name}: its generator is not fixed by its pin; checked nightly only`);
      return;
    }
  }

  const work = await mkdtemp(join(tmpdir(), `zitadel-conformance-${settings.framework}-`));
  try {
    const generated = await generate(work, settings, manifest.name);
    if (mode === "generate") {
      await write(fixtureDir, generated);
    } else {
      await check(fixtureDir, work, generated, manifest.name);
    }
  } finally {
    if (process.env.CONFORMANCE_KEEP_WORK_DIR !== "1") {
      await rm(work, { recursive: true, force: true });
    }
  }
}

/** Runs setup in `<work>/app` and returns the normalized files by path. */
async function generate(work, settings, name) {
  const app = join(work, "app");
  await mkdir(app);
  const server = await bootLocalServer({
    port: settings.generatePort,
    dir: join(work, "server"),
    serverBinary:
      process.env.ZITADEL_SERVER_BINARY ?? join(workspaceRoot, "dist", "server", "nextgen"),
  });
  try {
    const args = [
      cliBin,
      "setup",
      "--framework",
      settings.framework,
      "--server",
      server.baseUrl,
      "--dev-port",
      String(settings.appPort),
      "--non-interactive",
      "--json",
      "--no-git",
      "--skip-install",
    ];
    const result = spawnSync(process.execPath, args, {
      cwd: app,
      env: setupEnv(),
      encoding: "utf8",
      maxBuffer: 64 * 1024 * 1024,
    });
    const envelope = parseEnvelope(result.stdout);
    if (result.status !== 0 || envelope?.status !== "ok") {
      throw new Error(
        `zitadel setup --framework ${settings.framework} failed (exit ${result.status}):\n${result.stdout}\n${result.stderr}`,
      );
    }
  } finally {
    await server.stop();
  }

  const files = new Map();
  for (const path of appFiles(app)) {
    if (isDropped(path)) continue;
    files.set(path, await readFile(join(app, path)));
  }
  const packageJson = files.get("package.json");
  if (!packageJson) throw new Error("setup wrote no package.json");
  files.set(
    "package.json",
    Buffer.from(await normalizeManifest(packageJson.toString("utf8"), settings, name)),
  );
  return files;
}

/**
 * The generated package.json, made a workspace package: the fixture's name,
 * the scripts it keeps and the lane's, the workspace's own Zitadel packages,
 * the pnpm catalog for every dependency it holds (the repo's rule), and the
 * lane's harness dependencies.
 */
async function normalizeManifest(text, settings, name) {
  const generated = JSON.parse(text);
  const catalog = await readCatalog();
  const indent = text.startsWith("{\n\t") ? "\t" : 2;
  const {
    name: _name,
    private: _private,
    version,
    // The workspace's pnpm runs every fixture; a generator's own pin (`ng
    // new` writes npm) makes corepack refuse `pnpm run dev`, and pnpm 12
    // ignores a package's `pnpm` field (the TanStack CLI writes one).
    packageManager: _packageManager,
    pnpm: _pnpm,
    scripts = {},
    dependencies,
    devDependencies,
    ...rest
  } = generated;
  const mapped = (deps = {}) =>
    Object.fromEntries(
      Object.entries(deps)
        .filter(([dep]) => !UNLOADED_DEPENDENCIES.has(dep))
        .map(([dep, range]) => [dep, workspaceRange(dep, range, catalog)])
        .sort(([a], [b]) => a.localeCompare(b)),
    );
  const manifest = {
    name,
    private: true,
    version,
    license: "MIT",
    ...rest,
    scripts: {
      ...keptScripts(scripts),
      generate: "conformance-fixture generate",
      "check-generate": "conformance-fixture check",
      conformance: "playwright test",
    },
    dependencies: mapped(dependencies),
    devDependencies: Object.fromEntries(
      Object.entries({
        ...mapped(devDependencies),
        "@playwright/test": "catalog:",
        "@zitadel/conformance": "workspace:*",
        "@zitadel/testing": "workspace:*",
      }).sort(([a], [b]) => a.localeCompare(b)),
    ),
    conformance: settings,
  };
  return `${JSON.stringify(manifest, null, indent)}\n`;
}

/**
 * `workspace:*` for a Zitadel package, `catalog:` for one the catalog holds
 * (the lane runs the workspace's versions, conformance/README.md), and the
 * generated range for one it does not hold.
 */
function workspaceRange(dep, range, catalog) {
  if (dep.startsWith("@zitadel/")) return "workspace:*";
  return catalog.has(dep) ? "catalog:" : range;
}

/** The default catalog of pnpm-workspace.yaml: `name: range` lines under `catalog:`. */
async function readCatalog() {
  const lines = (await readFile(join(workspaceRoot, "pnpm-workspace.yaml"), "utf8")).split("\n");
  const catalog = new Map();
  const start = lines.indexOf("catalog:");
  for (const line of lines.slice(start + 1)) {
    if (line.trim() === "" || line.trim().startsWith("#")) continue;
    if (!line.startsWith(" ")) break;
    const entry = line.match(/^\s+(["']?)(.+?)\1:\s*(.+?)\s*$/);
    if (entry) catalog.set(entry[2], entry[3].replace(/^["']|["']$/g, ""));
  }
  return catalog;
}

/** Writes the generated files and deletes the ones setup no longer writes. */
async function write(fixtureDir, generated) {
  const changed = [];
  for (const path of await committedFiles(fixtureDir)) {
    if (!generated.has(path)) {
      await unlink(join(fixtureDir, path));
      changed.push(`deleted ${path}`);
    }
  }
  for (const [path, contents] of generated) {
    const current = await readFile(join(fixtureDir, path)).catch(() => undefined);
    if (current?.equals(contents)) continue;
    await mkdir(dirname(join(fixtureDir, path)), { recursive: true });
    await writeFile(join(fixtureDir, path), contents);
    changed.push(`${current ? "updated" : "created"} ${path}`);
  }
  console.log(changed.length > 0 ? changed.join("\n") : "fixture is up to date");
  if (changed.some((line) => line.endsWith(" package.json"))) {
    console.log("package.json changed: run `pnpm install` to update the lockfile");
  }
}

/** Fails, with a diff, when the committed fixture is not what setup writes. */
async function check(fixtureDir, work, generated, name) {
  const committed = new Set(await committedFiles(fixtureDir));
  const problems = [];
  for (const path of committed) {
    if (!generated.has(path)) problems.push(`${path}: in the fixture, but setup does not write it`);
  }
  const expectedDir = join(work, "expected");
  for (const [path, contents] of generated) {
    const current = await readFile(join(fixtureDir, path)).catch(() => undefined);
    if (!current) {
      problems.push(`${path}: setup writes it, but the fixture does not have it`);
      continue;
    }
    if (current.equals(contents)) continue;
    await mkdir(dirname(join(expectedDir, path)), { recursive: true });
    await writeFile(join(expectedDir, path), contents);
    const diff = spawnSync(
      "git",
      ["diff", "--no-index", "--no-color", "--", join(fixtureDir, path), join(expectedDir, path)],
      { encoding: "utf8" },
    );
    problems.push(`${path}: differs from what setup writes\n${diff.stdout}`);
  }
  if (problems.length > 0) {
    console.error(problems.join("\n"));
    console.error(
      `\n${name} is out of date with the CLI's scaffolding. Regenerate it:\n  turbo run generate --filter=${name} && pnpm install`,
    );
    process.exitCode = 1;
    return;
  }
  console.log(`${name} matches what setup writes (${generated.size} files)`);
}

/** The fixture's files git tracks or would track, less the lane's own. */
async function committedFiles(fixtureDir) {
  const out = execFileSync("git", ["ls-files", "-co", "--exclude-standard", "-z", "--", "."], {
    cwd: fixtureDir,
    encoding: "utf8",
  });
  return out
    .split("\0")
    .filter((path) => path !== "" && !HARNESS_FILES.has(path))
    .sort();
}

/**
 * The files a commit of the generated app would hold, by `/`-separated path:
 * what its own `.gitignore` files leave in. That leaves out what setup and the
 * framework's generator write for the machine rather than the repository
 * (install output, generated types such as `.svelte-kit/`, `.nuxt/` and
 * `next-env.d.ts`, which the dev server rewrites). The user's global excludes
 * are left out, so every machine gets the same answer.
 */
function appFiles(app) {
  execFileSync("git", ["init", "--quiet"], { cwd: app });
  const out = execFileSync(
    "git",
    ["-c", "core.excludesFile=/dev/null", "ls-files", "--others", "--exclude-standard", "-z"],
    { cwd: app, encoding: "utf8", maxBuffer: 64 * 1024 * 1024 },
  );
  return out
    .split("\0")
    .filter((path) => path !== "")
    .sort();
}

/**
 * The caller's environment without any Zitadel setting that could steer setup,
 * and without the `npm_*` variables of the package manager that started this
 * script. npm reads an inherited `npm_config_user_agent` as its own, so under
 * `pnpm run` every generator setup starts through `npx` would see pnpm and
 * install with it (the TanStack CLI then writes a `pnpm-workspace.yaml`).
 * Without them setup runs as from a plain shell, as `npx zitadel setup` does.
 */
function setupEnv() {
  const env = Object.fromEntries(
    Object.entries(process.env).filter(([key]) => !/^(ZITADEL_|NEXTGEN_|npm_)/.test(key)),
  );
  return { ...env, ZITADEL_TELEMETRY: "0", DO_NOT_TRACK: "1", NO_SKILLS_PROMPT: "1" };
}

function parseEnvelope(stdout) {
  try {
    return JSON.parse(stdout);
  } catch {
    return undefined;
  }
}

await main();
