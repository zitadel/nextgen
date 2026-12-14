import assert from "node:assert/strict";
import test from "node:test";
import { candidates, resources } from "./cleanup.mjs";
import { previewMigrator } from "./database.mjs";
import { accessHeaders, lifetime, plan, preview, previewKey, releaseTag } from "./lifecycle.mjs";
import { forward, route } from "./routes.mjs";

const now = Date.parse("2026-12-13T12:00:00Z");
const config = {
  target: "preview",
  pr: "12",
  sha: "a".repeat(40),
  subdomain: "example",
  run: "33",
  attempt: "1",
};

test("a push refreshes the PR without changing its origin, key or database", () => {
  const first = plan(config, now);
  const next = plan({ ...config, attempt: "2" }, now + 123);
  assert.equal(first.host, "nextgen-cf-pr-12.example.workers.dev");
  assert.deepEqual(first.workers, {
    gateway: first.name,
    api: `${first.name}-api`,
    public: `${first.name}-public`,
    console: `${first.name}-console`,
  });
  assert.equal(first.host, next.host);
  assert.equal(first.launcher.VERCEL_GIT_COMMIT_REF, "cf:pr:12");
  assert.deepEqual(first.launcher, next.launcher);
  assert.ok(!("NEXTGEN_PLATFORM_ROOT_USER_ID" in first.launcher));
  assert.notEqual(first.slot, next.slot);
  assert.equal(next.expires, now + 123 + 72 * 3600 * 1000);
  const seed = Buffer.alloc(32, 42).toString("base64");
  assert.equal(
    previewKey(seed, preview("12").ref),
    previewKey(seed, next.launcher.VERCEL_GIT_COMMIT_REF),
  );
  assert.notEqual(previewKey(seed, preview("12").ref), previewKey(seed, preview("13").ref));
  assert.throws(() => previewKey("weak", preview("12").ref));
});

test("only the exact public preview omits the Access credentials", (t) => {
  const original = process.env;
  t.after(() => {
    process.env = original;
  });
  process.env = {
    ...original,
    CF_ACCESS_CLIENT_ID: "client",
    CF_ACCESS_CLIENT_SECRET: "test",
  };
  const release = plan(config);
  assert.equal(accessHeaders(release, release.host), undefined);
  for (const host of ["", "*.example.workers.dev", plan({ ...config, pr: "123" }).host])
    assert.equal(accessHeaders(release, host)["CF-Access-Client-Id"], "client");
  for (const target of ["qa", "production"]) {
    const stable = plan({ ...config, target, version: "1.0.0" });
    assert.equal(stable.workers.public, `${stable.name}-public`);
    assert.equal(accessHeaders(stable, stable.host)["CF-Access-Client-Id"], "client");
  }
});

test("QA and explicit production tags are stable and outside the PR namespace", () => {
  const qa = plan({ ...config, target: "qa" });
  const prod = plan({ ...config, target: "production", version: "0.10.0" });
  assert.equal(qa.launcher.VERCEL_GIT_COMMIT_REF, "main");
  assert.equal(prod.launcher.VERCEL_GIT_COMMIT_REF, "refs/tags/v0.10.0");
  assert.equal(qa.expires, 0);
  assert.equal(prod.expires, 0);
  assert.notEqual(prod.name, qa.name);
  assert.equal(releaseTag("v0.1.0-alpha.28"), "v0.1.0-alpha.28");
  for (const invalid of [
    "latest",
    "main",
    "1.2",
    "v1.2.3\n",
    "--help",
    "v1.2.3/../../bad",
    "refs/tags/v1.2.3",
  ])
    assert.throws(() => releaseTag(invalid));
  for (const invalid of ["qa", "production", "01", "1/../../", "0", "1;echo", undefined])
    assert.throws(() => preview(invalid));
  assert.throws(() => plan({ ...config, subdomain: "evil.invalid" }));
  assert.throws(() => plan({ ...config, target: "production", version: "main" }));
});

test("preview migration requires a direct base URL and never echoes malformed credentials", () => {
  const url = "postgresql://role:private@preview.psdb.cloud:5432/postgres";
  const parsed = previewMigrator(`${url}?sslmode=disable`);
  assert.equal(parsed.searchParams.get("sslmode"), "verify-full");
  for (const invalid of [
    "malformed:private@",
    "private value",
    url.replace("5432", "6432"),
    url.replace("psdb.cloud", "psdb.cloud.example"),
    url.replace("/postgres", "/preview_db"),
  ]) {
    assert.throws(
      () => previewMigrator(invalid),
      (error) => !error.input && !error.message.includes("private"),
    );
  }
});

test("cleanup rechecks expiry and selects only the exact PR and its objects", () => {
  const old = new Date(now - lifetime).toISOString();
  const name = preview("12").name;
  const prefix = "cloudflare-build/0123456789ab/";
  const inv = {
    workers: [
      name,
      preview("123").name,
      "nextgen-cf1",
      "nextgen-cf2",
      "nextgen-cf-qa",
      "nextgen-cf-production",
      "nextgen-cf-pr-0",
      "other",
      `${name}-docs`,
      `${preview("123").name}-docs`,
      `${name}-docs-other`,
      `${name}-api`,
      `${name}-public`,
      `${name}-console`,
      `${name}-wasm`,
      `${name}-wasm-other`,
      `${name}-public-other`,
      `${preview("123").name}-console`,
    ].map((name, i) => ({
      name,
      id: String(i),
      deployed_on: i === 1 ? new Date(now).toISOString() : old,
    })),
    images: [name, `${name}-api`, `${name}-wasm`, preview("123").name, "nextgen-cf2"].map((n) => ({
      name: `${prefix + n}-base`,
      tags: ["abcdef012345"],
    })),
    roles: [
      { name: "ng_cf_pr_12_33_1", id: "abc1", created_at: old },
      { name: "ng_cf_pr_123_33_1", id: "abc2", created_at: old },
      { name: "nextgen_cf2_app", id: "abc3", created_at: old },
    ],
  };
  assert.deepEqual(candidates(inv, now), ["12"]);
  assert.deepEqual(resources("12", inv), {
    worker: inv.workers[0],
    services: inv.workers.slice(11, 15),
    tags: [
      `${prefix + name}-base:abcdef012345`,
      `${prefix + name}-api-base:abcdef012345`,
      `${prefix + name}-wasm-base:abcdef012345`,
    ],
    ids: ["abc1"],
  });
  inv.workers[0].deployed_on = new Date(now).toISOString();
  assert.deepEqual(candidates(inv, now), []);
  inv.workers.shift();
  assert.deepEqual(candidates(inv, now), ["12"]);
  assert.deepEqual(candidates({ ...inv, images: [], roles: [] }, now), ["12"]);
  inv.images[0].tags = ["unexpected"];
  assert.throws(() => resources("12", inv));
});

test("runtime stays dynamic and SPA fallback never turns a missing asset into HTML", () => {
  for (const path of [
    "/api/v1/users",
    "/console/runtime.json",
    "/readyz",
    "/oauth/authorize",
    "/users/me",
    "/idp/example/callback",
    "/.well-known/oauth-protected-resource/api",
  ])
    assert.deepEqual(route(path), { api: true });
  assert.equal(route("/console/projects").asset, "/console/index.html");
  assert.equal(route("/console/assets/missing.js").asset, "/console/assets/missing.js");
  assert.equal(route("/ui/console/signin").redirect, "/console/signin");
  assert.ok(route("/schemas/v1/app.json").schema);
  for (const path of ["/docs", "/cloud/api", "/cron/jobs", "/.well-known/other"])
    assert.deepEqual(route(path), {});
});

test("forward only edge-controlled request metadata", () => {
  const req = new Request("https://example.invalid", {
    headers: {
      "X-Forwarded-Host": "forged",
      Forwarded: "forged",
      "X-Vercel-Id": "forged",
      "X-Real-IP": "forged",
      "cf-connecting-ip": "192.0.2.1",
      "Cf-Access-Client-Secret": "secret",
      Cookie: "CF_Authorization=private; session=app",
      Authorization: "Bearer example",
    },
  });
  const { headers } = forward(req, "real.example", "generated");
  assert.equal(headers.get("x-forwarded-host"), "real.example");
  assert.equal(headers.get("x-vercel-id"), "generated");
  assert.equal(headers.get("x-forwarded-for"), "192.0.2.1");
  assert.equal(headers.get("authorization"), "Bearer example");
  assert.equal(headers.get("cookie"), "session=app");
  for (const key of ["cf-access-client-secret", "x-real-ip", "forwarded"])
    assert.ok(!headers.has(key));
});

test("only the designated short-lived role can receive preview 4022 grants", async () => {
  const { checkTraceRole } = await import("./wasm/hyperdrive.mjs");
  const experiment = {
    id: "a".repeat(32),
    role: "ng_cf_pr_4022_1234567890123_1",
    roleId: "b".repeat(12),
  };
  const rel = {
    ...plan({ ...config, pr: "4022" }, now),
    benchmarkHash: "c".repeat(64),
    experiment,
  };
  const host = "demo.psdb.cloud",
    db = "preview_cf_pr_4022_454ae7bf";
  const row = {
    id: experiment.roleId,
    name: experiment.role,
    username: "test.branch",
    access_host_url: host,
    status: "active",
    created_at: new Date().toISOString(),
    expires_at: new Date(Date.now() + 3600000).toISOString(),
  };
  assert.equal(checkTraceRole(rel, [row], host, db), "test");
  for (const change of [
    { id: "other" },
    { name: "other" },
    { with_replication: true },
    { expires_at: null },
    { username: "invalid" },
  ]) {
    assert.throws(() => checkTraceRole(rel, [{ ...row, ...change }], host, db));
  }
  assert.throws(() => checkTraceRole(rel, [row], host, "postgres"));
  assert.throws(() => checkTraceRole({ ...rel, target: "production" }, [row], host, db));
});
