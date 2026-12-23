import assert from "node:assert/strict";
import { mkdir, mkdtemp, readFile, readdir, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { test } from "vitest";

import { frameworkIds } from "./frameworks.mjs";
import { customerManifest, parseCatalog, prepareApp } from "./prepare-app.mjs";

const realRepoRoot = resolve(dirname(fileURLToPath(import.meta.url)), "../../..");
const registryUrl = "http://127.0.0.1:4873";

test("copies the framework's conformance app, installs it, and links it to a new project", async () => {
  const workDir = await mkdtemp(join(tmpdir(), "zitadel-journey-prepare-test-"));
  const calls = [];
  const image = "ghcr.io/zitadel/nextgen:test";

  try {
    const repoRoot = await fakeRepo(workDir, "react", {
      dependencies: { "@zitadel/sdk-react": "workspace:*", react: "catalog:" },
      devDependencies: {
        "@playwright/test": "catalog:",
        "@zitadel/conformance": "workspace:*",
        "@zitadel/testing": "workspace:*",
        vite: "catalog:",
      },
      scripts: { dev: "vite", conformance: "playwright test" },
    });
    const metadata = await prepareApp({
      env: {
        JOURNEY_APP_URL: "http://localhost:3010",
        JOURNEY_CLI_PACKAGE: "@zitadel/cli",
        JOURNEY_FRAMEWORK: "react",
        JOURNEY_REGISTRY_URL: registryUrl,
        JOURNEY_SDK_PACKAGE: "@zitadel/sdk-react",
        JOURNEY_WORK_DIR: workDir,
        JOURNEY_ZITADEL_PORT: "18080",
        ZITADEL_LOCAL_IMAGE: image,
      },
      logMetadata: false,
      repoRoot,
      runCapture: fakeCli(calls, "@zitadel/sdk-react"),
    });

    const appDir = join(workDir, "myapp");
    assert.equal(metadata.appDir, appDir);
    assert.equal(metadata.framework, "react");
    assert.equal(metadata.sdkPackage, "@zitadel/sdk-react");
    assert.equal(metadata.localRuntimeUrl, "http://localhost:18080");
    assert.equal(metadata.projectId, "proj_1");

    // The app as a customer's: no lane files, its packages from the registry.
    assert.deepEqual((await readdir(appDir)).sort(), [
      ".gitignore",
      "package-lock.json",
      "package.json",
      "src",
    ]);
    const manifest = JSON.parse(await readFile(join(appDir, "package.json"), "utf8"));
    assert.deepEqual(manifest, {
      name: "myapp",
      private: true,
      scripts: { dev: "vite" },
      dependencies: { "@zitadel/sdk-react": "latest", react: "^19.3.1" },
      devDependencies: { vite: "^8.0.0" },
    });

    const cli = (...stepArgs) => [
      "npx",
      "--yes",
      "@zitadel/cli@latest",
      ...stepArgs,
      "--cwd",
      appDir,
      "--non-interactive",
      "--json",
    ];
    assert.deepEqual(
      calls.map((call) => [call.command, ...call.args]),
      [
        ["npm", "install"],
        cli("doctor", "--port", "18080", "--runtime", "binary"),
        cli("start", "--port", "18080", "--runtime", "binary"),
        cli(
          "project",
          "create",
          "--origin",
          "http://localhost:3010",
          "--server",
          "local",
          "--public-prefix",
          "VITE_",
        ),
        cli("deploy", "--message", "Default configuration"),
      ],
    );
    assert.ok(calls.every((call) => call.cwd === appDir));
    assert.ok(calls.every((call) => call.env.ZITADEL_LOCAL_IMAGE === image));
    assert.ok(calls.every((call) => call.env.npm_config_registry === registryUrl));
    assert.ok(calls.every((call) => call.env.npm_config_cache === join(workDir, ".npm-cache")));
    assert.ok(calls.every((call) => call.env.TMPDIR === join(workDir, ".npm-tmp")));
    for (const step of ["doctor", "start", "project-create", "deploy", "metadata"]) {
      assert.ok(JSON.parse(await readFile(join(workDir, `${step}.json`), "utf8")), step);
    }
    // Each step's duration, for the runner's timing table.
    assert.deepEqual(await timedSteps(workDir), [
      { phase: "copy", ok: true },
      { phase: "install", ok: true },
      { phase: "doctor", ok: true },
      { phase: "start", ok: true },
      { phase: "project-create", ok: true },
      { phase: "deploy", ok: true },
    ]);
  } finally {
    await rm(workDir, { recursive: true, force: true });
  }
});

test("gives a dev script that names its port the journey's", async () => {
  const workDir = await mkdtemp(join(tmpdir(), "zitadel-journey-prepare-port-test-"));
  try {
    const repoRoot = await fakeRepo(workDir, "next", {
      dependencies: { "@zitadel/sdk-next": "workspace:*" },
      scripts: { dev: "next dev --port 3216" },
    });
    await prepareApp({
      env: freshNextEnv(workDir),
      logMetadata: false,
      repoRoot,
      runCapture: fakeCli([], "@zitadel/sdk-next"),
    });
    const manifest = JSON.parse(await readFile(join(workDir, "myapp", "package.json"), "utf8"));
    assert.equal(manifest.scripts.dev, "next dev --port 3010");
  } finally {
    await rm(workDir, { recursive: true, force: true });
  }
});

test("gives the app's login the method to offer first and records it", async () => {
  const workDir = await mkdtemp(join(tmpdir(), "zitadel-journey-prepare-first-test-"));

  try {
    const repoRoot = await fakeRepo(workDir, "next", {
      dependencies: { "@zitadel/sdk-next": "workspace:*" },
    });
    const loginPage = join("app", "login", "page.tsx");
    await mkdir(join(repoRoot, "conformance", "fixtures", "next", "app", "login"), {
      recursive: true,
    });
    await writeFile(
      join(repoRoot, "conformance", "fixtures", "next", loginPage),
      '<ZitadelLogin project={project} postSignInUrl="/profile" />\n',
    );
    const metadata = await prepareApp({
      env: { ...freshNextEnv(workDir), JOURNEY_FIRST: "passkey" },
      logMetadata: false,
      repoRoot,
      runCapture: fakeCli([], "@zitadel/sdk-next"),
    });

    assert.equal(
      await readFile(join(workDir, "myapp", loginPage), "utf8"),
      '<ZitadelLogin project={project} first="passkey" postSignInUrl="/profile" />\n',
    );
    assert.equal(metadata.first, "passkey");
  } finally {
    await rm(workDir, { recursive: true, force: true });
  }
});

test("refuses an app without a login to offer a method first", async () => {
  const workDir = await mkdtemp(join(tmpdir(), "zitadel-journey-prepare-first-test-"));

  try {
    const repoRoot = await fakeRepo(workDir, "next", {
      dependencies: { "@zitadel/sdk-next": "workspace:*" },
    });

    await assert.rejects(
      prepareApp({
        env: { ...freshNextEnv(workDir), JOURNEY_FIRST: "passkey" },
        logMetadata: false,
        repoRoot,
        runCapture: fakeCli([], "@zitadel/sdk-next"),
      }),
      /no page in .* shows a login to give first="passkey"/,
    );
  } finally {
    await rm(workDir, { recursive: true, force: true });
  }
});

test("creates the project on the remote lane's edge and keeps the runtime commands local", async () => {
  const workDir = await mkdtemp(join(tmpdir(), "zitadel-journey-prepare-remote-test-"));
  const calls = [];

  try {
    const repoRoot = await fakeRepo(workDir, "react", {
      dependencies: { "@zitadel/sdk-react": "workspace:*" },
    });
    await prepareApp({
      env: {
        JOURNEY_APP_URL: "http://localhost:3010",
        JOURNEY_CLI_PACKAGE: "@zitadel/cli",
        JOURNEY_FRAMEWORK: "react",
        JOURNEY_REGISTRY_URL: registryUrl,
        JOURNEY_SDK_PACKAGE: "@zitadel/sdk-react",
        JOURNEY_SERVER: "https://zitadel.test:18443",
        JOURNEY_WORK_DIR: workDir,
        JOURNEY_ZITADEL_PORT: "18080",
      },
      logMetadata: false,
      repoRoot,
      runCapture: fakeCli(calls, "@zitadel/sdk-react"),
    });

    const create = calls.find((call) => call.args.includes("create"));
    assert.equal(create.args[create.args.indexOf("--server") + 1], "https://zitadel.test:18443");
    for (const step of ["doctor", "start"]) {
      const call = calls.find((candidate) => candidate.args.includes(step));
      assert.equal(call.args[call.args.indexOf("--port") + 1], "18080");
      assert.ok(!call.args.includes("--server"), `${step} acts on the local runtime`);
    }
  } finally {
    await rm(workDir, { recursive: true, force: true });
  }
});

test("passes no public prefix for Angular, whose script hands the id to the app", async () => {
  const workDir = await mkdtemp(join(tmpdir(), "zitadel-journey-prepare-angular-test-"));
  const calls = [];

  try {
    const repoRoot = await fakeRepo(workDir, "angular", {
      dependencies: { "@zitadel/sdk-angular": "workspace:*" },
    });
    await prepareApp({
      env: {
        JOURNEY_APP_URL: "http://localhost:3010",
        JOURNEY_CLI_PACKAGE: "@zitadel/cli",
        JOURNEY_FRAMEWORK: "angular",
        JOURNEY_REGISTRY_URL: registryUrl,
        JOURNEY_SDK_PACKAGE: "@zitadel/sdk-angular",
        JOURNEY_WORK_DIR: workDir,
      },
      logMetadata: false,
      repoRoot,
      runCapture: fakeCli(calls, "@zitadel/sdk-angular", "pnpm"),
    });
    const create = calls.find((call) => call.args.includes("create"));
    assert.ok(!create.args.includes("--public-prefix"));
  } finally {
    await rm(workDir, { recursive: true, force: true });
  }
});

test("stops at a failed install and runs no CLI step", async () => {
  const workDir = await mkdtemp(join(tmpdir(), "zitadel-journey-prepare-install-test-"));

  try {
    const repoRoot = await fakeRepo(workDir, "next", {
      dependencies: { "@zitadel/sdk-next": "workspace:*" },
    });
    await assert.rejects(
      prepareApp({
        env: freshNextEnv(workDir),
        logMetadata: false,
        repoRoot,
        runCapture: async (command, args) => {
          if (command === "npm") {
            return { code: 1, stdout: "", stderr: "npm error ERESOLVE" };
          }
          if (args.includes("logs")) {
            return { code: 0, stdout: "{}\n", stderr: "" };
          }
          throw new Error(`unexpected command: ${command} ${args.join(" ")}`);
        },
      }),
      /npm install exited 1:\nnpm error ERESOLVE/,
    );
    assert.match(await readFile(join(workDir, "install.log"), "utf8"), /ERESOLVE/);
    assert.deepEqual(await timedSteps(workDir), [
      { phase: "copy", ok: true },
      { phase: "install", ok: false },
    ]);
  } finally {
    await rm(workDir, { recursive: true, force: true });
  }
});

test("collects local runtime logs when a CLI step fails", async () => {
  const workDir = await mkdtemp(join(tmpdir(), "zitadel-journey-prepare-fail-test-"));
  const calls = [];

  try {
    const repoRoot = await fakeRepo(workDir, "next", {
      dependencies: { "@zitadel/sdk-next": "workspace:*" },
    });
    await assert.rejects(
      prepareApp({
        env: freshNextEnv(workDir),
        logMetadata: false,
        repoRoot,
        runCapture: async (command, args, options) => {
          calls.push({ command, args, cwd: options.cwd });
          if (command === "npm" || args.includes("doctor")) {
            return { code: 0, stdout: `${JSON.stringify(okEnvelope(args))}\n`, stderr: "" };
          }
          if (args.includes("start")) {
            return {
              code: 1,
              stdout: `${JSON.stringify({ status: "error", message: "boom" })}\n`,
              stderr: "start failed",
            };
          }
          if (args.includes("logs")) {
            return {
              code: 0,
              stdout: `${JSON.stringify({ status: "ok", data: { logs: "runtime log" } })}\n`,
              stderr: "",
            };
          }
          throw new Error(`unexpected command: ${args.join(" ")}`);
        },
      }),
      /start exited 1/,
    );

    const logsCall = calls.find((call) => call.args.includes("logs"));
    assert.ok(logsCall);
    assert.equal(logsCall.args[logsCall.args.indexOf("--cwd") + 1], join(workDir, "myapp"));
    assert.equal(logsCall.cwd, join(workDir, "myapp"));
    const logs = JSON.parse(await readFile(join(workDir, "logs.json"), "utf8"));
    assert.equal(logs.data.logs, "runtime log");
    const start = JSON.parse(await readFile(join(workDir, "start.json"), "utf8"));
    assert.equal(start.status, "error");
    // The timings end at the failed step, so the table shows where the lane stopped.
    assert.deepEqual(await timedSteps(workDir), [
      { phase: "copy", ok: true },
      { phase: "install", ok: true },
      { phase: "doctor", ok: true },
      { phase: "start", ok: false },
    ]);
  } finally {
    await rm(workDir, { recursive: true, force: true });
  }
});

test("records log collection failures thrown as non-Error values", async () => {
  const workDir = await mkdtemp(join(tmpdir(), "zitadel-journey-prepare-non-error-test-"));

  try {
    const repoRoot = await fakeRepo(workDir, "next", {
      dependencies: { "@zitadel/sdk-next": "workspace:*" },
    });
    await assert.rejects(
      prepareApp({
        env: freshNextEnv(workDir),
        logMetadata: false,
        repoRoot,
        runCapture: async (command, args) => {
          if (command === "npm" || args.includes("doctor")) {
            return { code: 0, stdout: `${JSON.stringify(okEnvelope(args))}\n`, stderr: "" };
          }
          if (args.includes("start")) {
            return {
              code: 1,
              stdout: `${JSON.stringify({ status: "error", message: "boom" })}\n`,
              stderr: "start failed",
            };
          }
          if (args.includes("logs")) {
            throw null;
          }
          throw new Error(`unexpected command: ${command} ${args.join(" ")}`);
        },
      }),
      /start exited 1/,
    );

    assert.equal(
      await readFile(join(workDir, "logs.stderr.log"), "utf8"),
      "failed to collect local runtime logs: null\n",
    );
  } finally {
    await rm(workDir, { recursive: true, force: true });
  }
});

test("every conformance app resolves against the workspace catalog", async () => {
  const catalog = parseCatalog(await readFile(join(realRepoRoot, "pnpm-workspace.yaml"), "utf8"));
  for (const id of frameworkIds) {
    const fixture = JSON.parse(
      await readFile(join(realRepoRoot, "conformance", "fixtures", id, "package.json"), "utf8"),
    );
    const manifest = customerManifest(fixture, { appPort: 3010, catalog });
    const specs = Object.values({ ...manifest.dependencies, ...manifest.devDependencies });
    assert.ok(
      specs.every((spec) => !spec.startsWith("workspace:") && !spec.startsWith("catalog:")),
      `${id}: ${JSON.stringify(manifest)}`,
    );
    assert.equal(manifest.conformance, undefined, id);
    assert.equal(manifest.scripts.conformance, undefined, id);
  }
});

test("pins a package to the version the workspace installed, else its catalog range", () => {
  const manifest = customerManifest(
    {
      name: "@zitadel/conformance-angular",
      dependencies: {
        "@angular/core": "catalog:",
        "@angular/forms": "catalog:",
        rxjs: "~7.8.0",
        "@zitadel/sdk-angular": "workspace:*",
      },
    },
    {
      appPort: 3010,
      catalog: new Map([
        ["@angular/core", "^22.2.3"],
        ["@angular/forms", "22.2.3"],
      ]),
      installed: new Map([
        ["@angular/core", "22.2.3"],
        ["rxjs", "7.8.2"],
      ]),
    },
  );
  assert.deepEqual(manifest.dependencies, {
    "@angular/core": "22.2.3",
    "@angular/forms": "22.2.3",
    rxjs: "7.8.2",
    "@zitadel/sdk-angular": "latest",
  });
});

test("reads the default catalog of pnpm-workspace.yaml", () => {
  const catalog = parseCatalog(
    [
      "packages:",
      "  - apps/*",
      "catalog:",
      '  "@angular/core": ^22.2.3',
      "  # a comment",
      "  next: 16.4.2 # pinned",
      "catalogMode: strict",
      "  later: 9.9.9",
    ].join("\n"),
  );
  assert.deepEqual(Object.fromEntries(catalog), {
    "@angular/core": "^22.2.3",
    next: "16.4.2",
  });
});

/**
 * A repository root holding only what prepare-app reads: the framework's
 * conformance app, with its lane files and a stale install beside it, and
 * the workspace catalog.
 */
async function fakeRepo(workDir, framework, manifest) {
  const repoRoot = join(workDir, "repo");
  const fixtureDir = join(repoRoot, "conformance", "fixtures", framework);
  await mkdir(join(fixtureDir, "src"), { recursive: true });
  await mkdir(join(fixtureDir, "node_modules", "left-over"), { recursive: true });
  await writeFile(
    join(fixtureDir, "package.json"),
    `${JSON.stringify(
      {
        name: `@zitadel/conformance-${framework}`,
        private: true,
        ...manifest,
        conformance: { framework, appPort: 3210, zitadelPort: 8210 },
      },
      null,
      2,
    )}\n`,
  );
  await writeFile(join(fixtureDir, "src", "main.ts"), "export {};\n");
  await writeFile(join(fixtureDir, ".gitignore"), ".env*.local\n");
  for (const laneFile of ["conformance.spec.ts", "playwright.config.mts", "turbo.json"]) {
    await writeFile(join(fixtureDir, laneFile), "\n");
  }
  await writeFile(
    join(repoRoot, "pnpm-workspace.yaml"),
    ["catalog:", '  "@playwright/test": ^1.65.0', "  react: ^19.3.1", "  vite: ^8.0.0", ""].join(
      "\n",
    ),
  );
  return repoRoot;
}

/**
 * A double for npm and the CLI, recording each call into `calls`: npm install
 * writes a lockfile that resolves the SDK from the registry, `start` reports
 * the runtime's address and `project create` the new project's id.
 */
function fakeCli(calls, sdkPackage, lockfile = "npm") {
  return async (command, args, options) => {
    calls.push({ command, args, cwd: options.cwd, env: options.env });
    if (command === "npm") {
      await writeLockfile(options.cwd, sdkPackage, lockfile);
      return { code: 0, stdout: "added 1 package\n", stderr: "" };
    }
    return { code: 0, stdout: `${JSON.stringify(okEnvelope(args))}\n`, stderr: "" };
  };
}

async function writeLockfile(appDir, sdkPackage, lockfile) {
  if (lockfile === "pnpm") {
    await writeFile(
      join(appDir, "pnpm-lock.yaml"),
      [
        "lockfileVersion: '9.0'",
        "",
        "packages:",
        `  ${sdkPackage}@0.1.0:`,
        `    resolution: {tarball: ${registryUrl}/${sdkPackage}/-/package.tgz}`,
        "",
      ].join("\n"),
    );
    return;
  }
  await writeFile(
    join(appDir, "package-lock.json"),
    `${JSON.stringify(
      {
        packages: {
          [`node_modules/${sdkPackage}`]: {
            resolved: `${registryUrl}/${sdkPackage}/-/${sdkPackage.split("/").at(-1)}.tgz`,
          },
        },
      },
      null,
      2,
    )}\n`,
  );
}

function okEnvelope(args) {
  const command = args[2];
  const port = args.includes("--port") ? args[args.indexOf("--port") + 1] : "8080";
  if (command === "start") {
    return { status: "ok", data: { urls: { api: `http://localhost:${port}` } } };
  }
  if (command === "project") {
    return { status: "ok", data: { project_id: "proj_1", server: "http://localhost:8080" } };
  }
  return { status: "ok", data: { ok: true } };
}

/** A Next app's journey env, as the runner's fresh-app lane passes it. */
function freshNextEnv(workDir) {
  return {
    JOURNEY_APP_URL: "http://localhost:3010",
    JOURNEY_CLI_PACKAGE: "@zitadel/cli",
    JOURNEY_FRAMEWORK: "next",
    JOURNEY_REGISTRY_URL: registryUrl,
    JOURNEY_SDK_PACKAGE: "@zitadel/sdk-next",
    JOURNEY_WORK_DIR: workDir,
  };
}

/** The steps prepare-app timed into `timings.json`, without their durations. */
async function timedSteps(workDir) {
  const phases = JSON.parse(await readFile(join(workDir, "timings.json"), "utf8"));
  for (const { ms } of phases) {
    assert.ok(Number.isInteger(ms) && ms >= 0, `duration ${ms} is whole milliseconds`);
  }
  return phases.map(({ phase, ok }) => ({ phase, ok }));
}
