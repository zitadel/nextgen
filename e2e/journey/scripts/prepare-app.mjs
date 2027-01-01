import { appendFile, cp, mkdir, readdir, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join, relative, resolve, sep } from "node:path";
import { fileURLToPath } from "node:url";
import { spawn } from "node:child_process";

import { appPortFromUrl, frameworkForId } from "./frameworks.mjs";
import { errorMessage, packageName, parsePort } from "./lib.mjs";
import { timePhase } from "./timings.mjs";

const here = dirname(fileURLToPath(import.meta.url));
const defaultRepoRoot = resolve(here, "../../..");
const defaultRegistryUrl = "http://127.0.0.1:4873";
const defaultAppUrl = "http://localhost:3000";

export async function prepareApp(options = {}) {
  const env = options.env ?? process.env;
  const repoRoot = options.repoRoot ?? defaultRepoRoot;
  const framework = frameworkForId(options.framework ?? env.JOURNEY_FRAMEWORK ?? "next");
  const outputDir = resolve(
    env.JOURNEY_WORK_DIR ??
      join(tmpdir(), `zitadel-cli-journey-${framework.id}-${process.pid}-${Date.now()}`),
  );
  const appDir = resolve(env.JOURNEY_APP_DIR ?? join(outputDir, "myapp"));
  const registryUrl = env.JOURNEY_REGISTRY_URL ?? defaultRegistryUrl;
  const appUrl = env.JOURNEY_APP_URL ?? defaultAppUrl;
  const appPort = appPortFromUrl(appUrl);
  const zitadelPort = optionalPort(env.JOURNEY_ZITADEL_PORT, "JOURNEY_ZITADEL_PORT");
  const runtime = localRuntime(env.JOURNEY_RUNTIME);
  const first = options.first ?? env.JOURNEY_FIRST ?? "";
  // `local`, or the remote lane's https edge in front of the same local runtime.
  const server = options.server ?? (env.JOURNEY_SERVER || "local");
  const fs = {
    appendFile: options.appendFile ?? appendFile,
    cp: options.cp ?? cp,
    mkdir: options.mkdir ?? mkdir,
    readdir: options.readdir ?? readdir,
    readFile: options.readFile ?? readFile,
    rm: options.rm ?? rm,
    writeFile: options.writeFile ?? writeFile,
  };
  const runCaptureFn = options.runCapture ?? runCapture;
  const packageNameFn =
    options.packageName ?? ((relativePath) => packageName(repoRoot, relativePath, fs.readFile));
  const cliPackage = env.JOURNEY_CLI_PACKAGE ?? (await packageNameFn("apps/cli"));
  const sdkPackage =
    env.JOURNEY_SDK_PACKAGE ??
    env[`JOURNEY_SDK_${framework.id.toUpperCase()}_PACKAGE`] ??
    (await packageNameFn(framework.sdkPackageDir));
  const npmEnv = npmEnvironment(env, registryUrl, outputDir);

  await fs.rm(appDir, { recursive: true, force: true });
  await fs.mkdir(outputDir, { recursive: true });
  await fs.mkdir(npmEnv.TMPDIR, { recursive: true });

  // How long each step took, for the runner's timing table (timings.mjs).
  // Written in `finally`, so a failed step is in it too.
  const phases = [];
  let startJson;
  let createJson;
  try {
    // The framework's conformance app, the hand-kept app wired as its SDK's
    // skill says, stands in for the customer's own: installed from the
    // journey registry, then linked to a new project and deployed, as an
    // agent does with the zitadel-add-login skill.
    await timePhase(phases, "copy", () =>
      copyFixtureApp({ appDir, appPort, first, framework, fs, repoRoot }),
    );
    await timePhase(phases, "install", () =>
      runInstall({ appDir, env: npmEnv, outputDir, runCapture: runCaptureFn, fs }),
    );
    await timePhase(phases, "doctor", () =>
      runCliJsonStep({
        appDir,
        cliPackage,
        env: npmEnv,
        outputDir,
        runCapture: runCaptureFn,
        step: "doctor",
        stepArgs: withRuntime(withPort(["doctor"], zitadelPort), runtime),
        writeFile: fs.writeFile,
      }),
    );
    startJson = await timePhase(phases, "start", () =>
      runCliJsonStep({
        appDir,
        cliPackage,
        env: npmEnv,
        outputDir,
        runCapture: runCaptureFn,
        step: "start",
        stepArgs: withRuntime(withPort(["start"], zitadelPort), runtime),
        writeFile: fs.writeFile,
      }),
    );
    createJson = await timePhase(phases, "project-create", () =>
      runCliJsonStep({
        appDir,
        cliPackage,
        env: npmEnv,
        outputDir,
        runCapture: runCaptureFn,
        step: "project-create",
        stepArgs: [
          "project",
          "create",
          "--origin",
          appUrl,
          "--server",
          server,
          ...(framework.publicPrefix ? ["--public-prefix", framework.publicPrefix] : []),
        ],
        writeFile: fs.writeFile,
      }),
    );
    await timePhase(phases, "deploy", () =>
      runCliJsonStep({
        appDir,
        cliPackage,
        env: npmEnv,
        outputDir,
        runCapture: runCaptureFn,
        step: "deploy",
        stepArgs: ["deploy", "--message", "Default configuration"],
        writeFile: fs.writeFile,
      }),
    );
  } catch (error) {
    await collectLocalRuntimeLogs({
      appDir,
      cliPackage,
      env: npmEnv,
      outputDir,
      runCapture: runCaptureFn,
      writeFile: fs.writeFile,
    });
    throw error;
  } finally {
    await fs.writeFile(join(outputDir, "timings.json"), `${JSON.stringify(phases, null, 2)}\n`);
  }

  await assertLocalPackageResolution({
    appDir,
    readFile: fs.readFile,
    registryUrl,
    sdkPackage,
  });

  const metadata = {
    appDir,
    appUrl,
    cliPackage,
    doctorPath: join(outputDir, "doctor.json"),
    first: first || null,
    framework: framework.id,
    frameworkDisplayName: framework.displayName,
    localRuntimeUrl: startJson?.data?.urls?.api ?? null,
    projectCreatePath: join(outputDir, "project-create.json"),
    projectId: createJson?.data?.project_id ?? null,
    runtime,
    outputDir,
    registryUrl,
    runtimeMetadataPath: join(appDir, ".zitadel/local/runtime.json"),
    sdkPackage,
    server: createJson?.data?.server ?? null,
    startPath: join(outputDir, "start.json"),
    expectsProtectedRouteRedirect: framework.expectsProtectedRouteRedirect,
  };
  const metadataPath = join(outputDir, "metadata.json");
  await fs.writeFile(metadataPath, `${JSON.stringify(metadata, null, 2)}\n`);

  await exportEnv("JOURNEY_APP_DIR", appDir, fs.appendFile, env);
  await exportEnv("JOURNEY_APP_URL", appUrl, fs.appendFile, env);
  await exportEnv("JOURNEY_FRAMEWORK", framework.id, fs.appendFile, env);
  if (first) {
    await exportEnv("JOURNEY_FIRST", first, fs.appendFile, env);
  }
  await exportEnv("JOURNEY_OUTPUT_DIR", outputDir, fs.appendFile, env);
  await exportOutput("app_dir", appDir, fs.appendFile, env);
  await exportOutput("framework", framework.id, fs.appendFile, env);
  await exportOutput("output_dir", outputDir, fs.appendFile, env);

  if (options.logMetadata !== false) {
    console.log(JSON.stringify(metadata, null, 2));
  }
  return metadata;
}

/**
 * What a conformance fixture holds for its own lane, or a run left behind,
 * and the copied app does without: the lane's Playwright config and spec, its
 * turbo config, and installs and build output.
 */
const FIXTURE_LANE_FILES = new Set([
  "conformance.spec.ts",
  "playwright.config.mts",
  "turbo.json",
  "node_modules",
  ".turbo",
  ".next",
  ".nuxt",
  ".output",
  ".svelte-kit",
  ".astro",
  ".angular",
  "dist",
  "playwright-report",
  "test-results",
]);

/** The workspace packages a fixture lane needs and an app of a customer does not. */
const FIXTURE_LANE_PACKAGES = new Set([
  "@zitadel/conformance",
  "@zitadel/testing",
  "@playwright/test",
]);

/**
 * Copies `conformance/fixtures/<framework>` into the app directory as an app
 * of a customer: without the lane's files, named `myapp`, its `@zitadel/*`
 * packages taken from the journey registry, its other packages at the exact
 * versions the workspace's lockfile installed for the conformance app (else
 * its `catalog:` range from pnpm-workspace.yaml), and its dev server on the
 * journey's port. Exact versions keep npm from resolving a catalog range past
 * a package another one pins (`@angular/forms` peers on one `@angular/core`).
 * With `first`, the app's login offers that method first.
 */
export async function copyFixtureApp({ appDir, appPort, first, framework, fs, repoRoot }) {
  const fixtureDir = join(repoRoot, "conformance", "fixtures", framework.id);
  await fs.cp(fixtureDir, appDir, {
    recursive: true,
    filter: (source) => {
      const rel = relative(fixtureDir, source);
      return rel === "" || !FIXTURE_LANE_FILES.has(rel.split(sep)[0]);
    },
  });
  const catalog = parseCatalog(await fs.readFile(join(repoRoot, "pnpm-workspace.yaml"), "utf8"));
  const manifestPath = join(appDir, "package.json");
  const manifest = JSON.parse(await fs.readFile(manifestPath, "utf8"));
  const installed = await installedVersions(manifest, { fixtureDir, fs });
  await fs.writeFile(
    manifestPath,
    `${JSON.stringify(customerManifest(manifest, { appPort, catalog, installed }), null, 2)}\n`,
  );
  if (first) {
    await offerFirst({ appDir, first, fs });
  }
}

/**
 * Give the login on the app's pages the option `first`, as a customer would:
 * beside the page to go to afterwards, which every app names, as an attribute
 * or as a prop.
 */
async function offerFirst({ appDir, first, fs }) {
  const option = /(?:post-sign-in-url|\[?postSignInUrl\]?)=/g;
  let changed = 0;
  for (const entry of await fs.readdir(appDir, { recursive: true, withFileTypes: true })) {
    if (!entry.isFile()) continue;
    const path = join(entry.parentPath, entry.name);
    const source = await fs.readFile(path, "utf8");
    const edited = source.replace(option, `first="${first}" $&`);
    if (edited === source) continue;
    await fs.writeFile(path, edited);
    changed += 1;
  }
  if (changed === 0) {
    throw new Error(`no page in ${appDir} shows a login to give first="${first}"`);
  }
}

/**
 * The version pnpm installed for each of the fixture's dependencies, read
 * from its `node_modules`; a package the workspace has not installed is left
 * out, and keeps its range.
 */
async function installedVersions(manifest, { fixtureDir, fs }) {
  const installed = new Map();
  for (const field of ["dependencies", "devDependencies"]) {
    for (const [name, spec] of Object.entries(manifest[field] ?? {})) {
      if (spec.startsWith("workspace:")) continue;
      try {
        const pkg = JSON.parse(
          await fs.readFile(join(fixtureDir, "node_modules", name, "package.json"), "utf8"),
        );
        if (typeof pkg.version === "string") installed.set(name, pkg.version);
      } catch {
        // Not installed in this checkout: the range stands.
      }
    }
  }
  return installed;
}

/**
 * The fixture's package.json as a customer's app would have it. A dev script
 * that names its port gets the journey's, which project create admits as the
 * app's origin; the runner passes it on the command line too. `installed`
 * pins a package to the version the workspace installed.
 */
export function customerManifest(manifest, { appPort, catalog, installed = new Map() }) {
  const { conformance: _lane, ...rest } = manifest;
  const scripts = { ...(rest.scripts ?? {}) };
  delete scripts.conformance;
  if (typeof scripts.dev === "string") {
    scripts.dev = scripts.dev.replace(/--port[=\s]+\d+/, `--port ${appPort}`);
  }
  const result = { ...rest, name: "myapp", scripts };
  for (const field of ["dependencies", "devDependencies"]) {
    if (!rest[field]) continue;
    const dependencies = {};
    for (const [name, spec] of Object.entries(rest[field])) {
      if (FIXTURE_LANE_PACKAGES.has(name)) continue;
      dependencies[name] = resolveSpec(name, spec, catalog, installed);
    }
    result[field] = dependencies;
  }
  return result;
}

function resolveSpec(name, spec, catalog, installed) {
  if (spec.startsWith("workspace:")) {
    // The journey registry serves the packed workspace packages, and only them, as `latest`.
    return "latest";
  }
  const version = installed.get(name);
  if (version) {
    return version;
  }
  if (spec === "catalog:") {
    const version = catalog.get(name);
    if (!version) {
      throw new Error(`pnpm-workspace.yaml's catalog has no version for ${name}`);
    }
    return version;
  }
  return spec;
}

/**
 * The default catalog of pnpm-workspace.yaml, `name -> version`. Its entries
 * are one `name: version` line each, the name quoted when it is scoped.
 */
export function parseCatalog(text) {
  const catalog = new Map();
  let inCatalog = false;
  for (const line of text.split("\n")) {
    if (/^catalog:\s*$/.test(line)) {
      inCatalog = true;
      continue;
    }
    if (!inCatalog) continue;
    if (/^\S/.test(line)) break;
    const entry = line.match(/^\s+("?)([^"\s#][^"]*?)\1:\s*(\S+)\s*(?:#.*)?$/);
    if (entry) {
      catalog.set(entry[2], entry[3].replace(/^["']|["']$/g, ""));
    }
  }
  return catalog;
}

async function runInstall(input) {
  const result = await input.runCapture("npm", ["install"], {
    cwd: input.appDir,
    env: input.env,
  });
  await input.fs.writeFile(
    join(input.outputDir, "install.log"),
    `${result.stdout}\n${result.stderr}`,
  );
  if (result.code !== 0) {
    throw new Error(`npm install exited ${result.code}:\n${result.stderr.slice(-4000)}`);
  }
}

export function cliStepArgs(cliPackage, stepArgs, cwd) {
  const cwdArgs = cwd ? ["--cwd", cwd] : [];
  return ["--yes", `${cliPackage}@latest`, ...stepArgs, ...cwdArgs, "--non-interactive", "--json"];
}

async function runCliJsonStep(input) {
  const result = await input.runCapture(
    "npx",
    cliStepArgs(input.cliPackage, input.stepArgs, input.appDir),
    {
      cwd: input.appDir,
      env: input.env,
    },
  );
  await input.writeFile(join(input.outputDir, `${input.step}.json`), result.stdout);
  await input.writeFile(join(input.outputDir, `${input.step}.stderr.log`), result.stderr);

  let parsed;
  try {
    parsed = JSON.parse(result.stdout);
  } catch (error) {
    throw new Error(`${input.step} stdout was not JSON: ${String(error)}\n${result.stdout}`, {
      cause: error,
    });
  }

  if (input.expectFailure) {
    if (result.code === 0 || parsed.status === "ok") {
      throw new Error(
        `${input.step} was expected to fail but returned status ` +
          `${JSON.stringify(parsed.status)} (exit ${result.code})`,
      );
    }
    return parsed;
  }
  if (result.code !== 0) {
    throw new Error(`${input.step} exited ${result.code}: ${parsed.message ?? result.stderr}`);
  }
  if (parsed.status !== "ok") {
    throw new Error(`${input.step} returned status ${JSON.stringify(parsed.status)}`);
  }
  return parsed;
}

async function collectLocalRuntimeLogs(input) {
  let result;
  try {
    result = await input.runCapture(
      "npx",
      cliStepArgs(input.cliPackage, ["logs", "--tail", "400"], input.appDir),
      { cwd: input.appDir, env: input.env },
    );
  } catch (error) {
    await input.writeFile(
      join(input.outputDir, "logs.stderr.log"),
      `failed to collect local runtime logs: ${errorMessage(error)}\n`,
    );
    return;
  }
  await input.writeFile(join(input.outputDir, "logs.json"), result.stdout);
  await input.writeFile(join(input.outputDir, "logs.stderr.log"), result.stderr);
}

async function assertLocalPackageResolution(input) {
  const appPackage = JSON.parse(await input.readFile(join(input.appDir, "package.json"), "utf8"));
  const dependencies = {
    ...(appPackage.dependencies ?? {}),
    ...(appPackage.devDependencies ?? {}),
  };
  if (!dependencies[input.sdkPackage]) {
    throw new Error(`the app's package.json does not depend on ${input.sdkPackage}`);
  }

  const packageLockText = await readOptionalFile(
    join(input.appDir, "package-lock.json"),
    input.readFile,
  );
  if (packageLockText) {
    assertNpmLockfileResolution({
      lockfile: JSON.parse(packageLockText),
      registryUrl: input.registryUrl,
      sdkPackage: input.sdkPackage,
    });
    return;
  }

  const pnpmLockText = await readOptionalFile(join(input.appDir, "pnpm-lock.yaml"), input.readFile);
  if (pnpmLockText) {
    assertPnpmLockfileResolution({
      lockfile: pnpmLockText,
      registryUrl: input.registryUrl,
      sdkPackage: input.sdkPackage,
    });
    return;
  }

  throw new Error("the app has no supported lockfile (package-lock.json or pnpm-lock.yaml)");
}

function assertNpmLockfileResolution(input) {
  const packageScope = input.sdkPackage.split("/")[0];
  const scopedNodeModulePrefix = `node_modules/${packageScope}/`;
  const lockedZitadelPackages = Object.entries(input.lockfile.packages ?? {}).filter(([name]) =>
    name.startsWith(scopedNodeModulePrefix),
  );
  if (lockedZitadelPackages.length === 0) {
    throw new Error(`package-lock.json does not contain ${packageScope} packages`);
  }
  for (const [name, entry] of lockedZitadelPackages) {
    const resolved = entry?.resolved;
    if (typeof resolved !== "string" || !resolved.startsWith(input.registryUrl)) {
      throw new Error(`${name} resolved outside the temporary registry: ${resolved}`);
    }
  }
}

function assertPnpmLockfileResolution(input) {
  if (!input.lockfile.includes(input.sdkPackage)) {
    throw new Error(`pnpm-lock.yaml does not contain ${input.sdkPackage}`);
  }
  if (!input.lockfile.includes(input.registryUrl)) {
    throw new Error(`pnpm-lock.yaml does not contain the temporary registry ${input.registryUrl}`);
  }
}

async function readOptionalFile(path, readFileFn) {
  try {
    return await readFileFn(path, "utf8");
  } catch (error) {
    if (error?.code === "ENOENT") {
      return null;
    }
    throw error;
  }
}

function npmEnvironment(env, registryUrl, outputDir) {
  const next = { ...env };
  for (const key of Object.keys(next)) {
    if (key.startsWith("npm_config_")) {
      delete next[key];
    }
  }
  return {
    ...next,
    npm_config_audit: "false",
    npm_config_cache: join(outputDir, ".npm-cache"),
    npm_config_fund: "false",
    npm_config_prefer_online: "true",
    npm_config_registry: registryUrl,
    npm_config_yes: "true",
    // npm has no `tmp` setting any more and warns about npm_config_tmp; it
    // takes its scratch directory from TMPDIR.
    TMPDIR: join(outputDir, ".npm-tmp"),
  };
}

function optionalPort(value, name) {
  return value ? parsePort(value, name) : undefined;
}

function withPort(args, port) {
  if (!port) return args;
  return [...args, "--port", String(port)];
}

function withRuntime(args, runtime) {
  return [...args, "--runtime", runtime];
}

function localRuntime(value) {
  if (value === undefined || value === "") {
    return "binary";
  }
  if (value === "binary" || value === "docker") {
    return value;
  }
  throw new Error(`JOURNEY_RUNTIME must be binary or docker, got ${value}`);
}

function runCapture(command, args, options) {
  return new Promise((resolveRun, reject) => {
    const child = spawn(command, args, {
      ...options,
      stdio: ["ignore", "pipe", "pipe"],
    });
    let stdout = "";
    let stderr = "";
    child.stdout.setEncoding("utf8");
    child.stderr.setEncoding("utf8");
    child.stdout.on("data", (chunk) => {
      stdout += chunk;
    });
    child.stderr.on("data", (chunk) => {
      stderr += chunk;
    });
    child.on("error", reject);
    child.on("close", (code) => {
      resolveRun({ code: code ?? 1, stdout, stderr });
    });
  });
}

async function exportEnv(name, value, appendFileFn, env) {
  if (!env.GITHUB_ENV) return;
  await appendFileFn(env.GITHUB_ENV, `${name}=${value}\n`);
}

async function exportOutput(name, value, appendFileFn, env) {
  if (!env.GITHUB_OUTPUT) return;
  await appendFileFn(env.GITHUB_OUTPUT, `${name}=${value}\n`);
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    await prepareApp();
  } catch (error) {
    console.error(errorMessage(error));
    process.exit(1);
  }
}
