import assert from "node:assert/strict";
import { mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { afterEach, beforeEach, test } from "vitest";

import { cliEnv, findReports, oidcToken, uploadCoverage } from "./codecov-upload.mjs";

const LCOV = "test-output/vitest/coverage/lcov.info";
let root;

async function put(path, content) {
  await mkdir(dirname(join(root, path)), { recursive: true });
  await writeFile(join(root, path), content);
}

beforeEach(async () => {
  root = await mkdtemp(join(tmpdir(), "codecov-upload-"));
  await put("package.json", JSON.stringify({ name: "@zitadel/source" }));
  await put(LCOV, "TN:\n");
  await put("packages/sdk-a/package.json", JSON.stringify({ name: "@zitadel/sdk-a" }));
  await put(`packages/sdk-a/${LCOV}`, "TN:\n");
  await put("packages/untested/package.json", JSON.stringify({ name: "@zitadel/untested" }));
  await put("node_modules/dep/package.json", JSON.stringify({ name: "dep" }));
  await put(`node_modules/dep/${LCOV}`, "TN:\n");
});

afterEach(async () => {
  await rm(root, { recursive: true, force: true });
});

test("finds each package's report, outside node_modules, flagged by its unscoped name", async () => {
  assert.deepEqual(await findReports(root), [
    { flag: "sdk-a", file: `packages/sdk-a/${LCOV}` },
    { flag: "source", file: LCOV },
  ]);
});

test("uploads every report and each lane's repo-relative Go profile, warns on a failure and notifies last", async () => {
  await put(
    "apps/server/test-output/go/unit.out",
    "mode: set\ngithub.com/zitadel/nextgen/internal/x.go:1.1,2.2 1 1\n",
  );
  await put(
    "apps/server/test-output/go/sqlite.out",
    "mode: set\ngithub.com/zitadel/nextgen/internal/y.go:1.1,2.2 1 1\n",
  );
  // A lane whose tests failed leaves only this.
  await put("apps/server/test-output/go/postgres.partial", "mode: set\n");
  const calls = [];
  const warnings = [];
  const cli = async (args) => {
    calls.push(args);
    if (args.includes("sdk-a")) throw new Error("HTTP 500");
  };

  const done = await uploadCoverage({ root, tmp: root, cli, warn: (m) => warnings.push(m) });

  assert.deepEqual(done, {
    uploaded: ["sdk-a", "source", "server-sqlite", "server-unit"],
    failed: ["sdk-a"],
  });
  assert.deepEqual(warnings, ["The coverage upload of sdk-a failed"]);
  assert.deepEqual(calls.at(-1), [
    "send-notifications",
    "--fail-on-error",
    "--git-service",
    "github",
  ]);
  const go = calls.find((args) => args.includes("server-unit"));
  assert.equal(
    await readFile(go.at(-1), "utf8"),
    "mode: set\napps/api/internal/x.go:1.1,2.2 1 1\n",
  );
  const sqlite = calls.find((args) => args.includes("server-sqlite"));
  assert.equal(
    await readFile(sqlite.at(-1), "utf8"),
    "mode: set\napps/api/internal/y.go:1.1,2.2 1 1\n",
  );
});

test("without a Go profile, uploads only the lcov reports", async () => {
  const flags = [];
  await uploadCoverage({
    root,
    tmp: root,
    cli: async (args) => flags.push(args[args.indexOf("-F") + 1]),
    warn: () => {},
  });
  assert.deepEqual(flags.slice(0, -1), ["sdk-a", "source"]);
});

test("with no report at all, sends no notification", async () => {
  await rm(join(root, LCOV));
  await rm(join(root, "packages/sdk-a", LCOV));
  const calls = [];
  const done = await uploadCoverage({
    root,
    tmp: root,
    cli: async (args) => calls.push(args),
    warn: () => {},
  });
  assert.deepEqual(done, { uploaded: [], failed: [] });
  assert.deepEqual(calls, []);
});

test("uploads at most six at a time", async () => {
  for (let i = 0; i < 10; i++) {
    await put(`packages/p${i}/package.json`, JSON.stringify({ name: `@zitadel/p${i}` }));
    await put(`packages/p${i}/${LCOV}`, "TN:\n");
  }
  let running = 0;
  let most = 0;
  const cli = async () => {
    most = Math.max(most, ++running);
    await new Promise((resolve) => setTimeout(resolve, 5));
    running--;
  };
  const done = await uploadCoverage({ root, tmp: root, cli, warn: () => {} });
  assert.equal(done.uploaded.length, 12);
  assert.equal(most, 6);
});

test("passes the CLI GitHub's context and the upload token, and no other credential", () => {
  const env = cliEnv(
    {
      GITHUB_SHA: "abc",
      RUNNER_TEMP: "/tmp",
      CI: "true",
      PATH: "/bin",
      TURBO_TOKEN: "turbo",
      ACTIONS_ID_TOKEN_REQUEST_URL: "https://token.example",
      ACTIONS_ID_TOKEN_REQUEST_TOKEN: "bearer",
      CIRCLE_TOKEN: "x",
    },
    "jwt",
  );
  assert.deepEqual(env, {
    GITHUB_SHA: "abc",
    RUNNER_TEMP: "/tmp",
    CI: "true",
    PATH: "/bin",
    CODECOV_TOKEN: "jwt",
  });
});

test("asks for a token with Codecov's audience, and refuses a run without one", async () => {
  const env = {
    ACTIONS_ID_TOKEN_REQUEST_URL: "https://token.example/id?api-version=2.0",
    ACTIONS_ID_TOKEN_REQUEST_TOKEN: "bearer-1",
  };
  let asked;
  const token = await oidcToken(env, async (url, init) => {
    asked = { url: String(url), auth: init.headers.authorization };
    return Response.json({ value: "jwt" });
  });
  assert.equal(token, "jwt");
  assert.deepEqual(asked, {
    url: "https://token.example/id?api-version=2.0&audience=https%3A%2F%2Fcodecov.io",
    auth: "bearer bearer-1",
  });

  await assert.rejects(oidcToken({}), /No OIDC token/);
  await assert.rejects(
    oidcToken(env, async () => Response.json({ value: null })),
    /has no token/,
  );
});
