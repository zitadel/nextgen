import { randomBytes } from "node:crypto";
import { appendFileSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";
import { prepare } from "./database.mjs";
import { bindHyperdrive } from "./wasm/hyperdrive.mjs";
import { accessHeaders, cloudflare, dir, need, previewKey } from "./lifecycle.mjs";

const release = JSON.parse(readFileSync(join(dir, "release.json"), "utf8"));
if (release.target !== need("TARGET")) throw new Error("Unexpected build target");
const base = release.launcher.NEXTGEN_SERVER_PUBLIC_BASE;
const preview = release.target === "preview";
const keys = {
  MASTER_KEY_PEM_B64: preview
    ? previewKey(need("CF_PREVIEW_KEY_SEED"), release.launcher.VERCEL_GIT_COMMIT_REF)
    : need("CF_MASTER_KEY_PEM_B64"),
  CRON_SECRET: randomBytes(42).toString("base64url"),
};
need("CLOUDFLARE_ACCOUNT_ID");
need("CLOUDFLARE_API_TOKEN");
const headers = accessHeaders(release);
const temporary = mkdtempSync(join(tmpdir(), "nextgen-cf-"));
try {
  for (const unit of ["public", "console"]) {
    cloudflare(["deploy", "--prebuilt"], { cwd: join(dir, unit) });
  }
  const url = prepare(release, keys, temporary);
  if (release.benchmarkHash) await bindHyperdrive(release, url);
  const secrets = join(temporary, "secrets.json");
  writeFileSync(secrets, JSON.stringify({ ...keys, CLOUD_DATABASE_URL: url }), {
    mode: 0o600,
  });
  for (const unit of release.benchmarkHash ? ["wasm", "api"] : ["api"]) {
    cloudflare(
      [
        "deploy",
        "--prebuilt",
        "--secrets-file",
        secrets,
        "--durable-objects-code-update-mode",
        "immediate",
      ],
      { cwd: join(dir, unit) },
    );
  }
  // Publish the only externally reachable Worker last. Only the private
  // API implementations receive the secrets file.
  cloudflare(["deploy", "--prebuilt"], { cwd: join(dir, "gateway") });
} finally {
  rmSync(temporary, { recursive: true, force: true });
}

// Never pass Access headers to a redirected host. A stale release returning
// 200 is not a successful rollout.
const checks = {
  "/readyz": "api",
  "/console/runtime.json": "api",
  "/console/": "console",
  "/": "public",
  "/docs": "public",
  "/docs/index.md": "public",
  "/docs/api/search?query=passkey": "public",
  "/schemas/v1/user-schema.json": "public",
};
for (const [path, unit] of Object.entries(checks)) {
  const deadline = Date.now() + 120_000;
  let ready = false;
  do {
    try {
      const res = await fetch(base + path, {
        redirect: "manual",
        headers,
        signal: AbortSignal.timeout(45_000),
      });
      const matches =
        res.status === 200 &&
        res.headers.get("x-nextgen-release") === release.slot &&
        res.headers.get("x-nextgen-service") === unit &&
        res.headers.get("x-nextgen-service-release") === release.slot;
      if (matches && path.endsWith(".json")) ready = !!(await res.json());
      else if (matches && path === "/console/")
        ready = (await res.text()).includes("/console/assets/");
      else if (matches && (path === "/" || path === "/docs"))
        ready =
          res.headers.get("content-security-policy")?.includes("'sha256-") &&
          (await res.text()).includes(path === "/" ? "/_next/static/" : "/docs/_next/static/");
      else if (matches && path.endsWith(".md")) ready = (await res.text()).includes(`${base}/docs`);
      else if (matches && path.startsWith("/docs/api/search")) {
        const results = await res.json();
        ready = Array.isArray(results) && results.length > 0;
      } else {
        await res.body?.cancel();
        ready = matches;
      }
    } catch {
      /* DNS, propagation or cold start */
    }
    if (!ready) await sleep(3000);
  } while (!ready && Date.now() < deadline);
  if (!ready) throw new Error(`Readiness failed for ${path}`);
}
const anonymous = await fetch(base + (headers ? "/console/" : "/api/v1/users/me/projects"), {
  redirect: "manual",
  signal: AbortSignal.timeout(15000),
});
await anonymous.body?.cancel();
if (!headers) {
  if (anonymous.status !== 401 || anonymous.headers.get("x-nextgen-release") !== release.slot)
    throw new Error("Expected the public preview API to require a ZITADEL session");
} else if (
  ![302, 303, 401, 403].includes(anonymous.status) ||
  anonymous.headers.has("x-nextgen-release")
) {
  throw new Error(
    "Expected Cloudflare Access to block anonymous requests. Check the account policy.",
  );
}
const summary =
  (preview ? `[Website](${base}/) · [Docs](${base}/docs) · ` : "") +
  "[Open console](" +
  base +
  "/console/) · [API readiness](" +
  base +
  "/readyz) · " +
  release.launcher.VERCEL_GIT_COMMIT_SHA +
  (preview ? ` · expires ${new Date(release.expires).toISOString()}` : "");
appendFileSync(need("GITHUB_STEP_SUMMARY"), `${summary}\n`);
appendFileSync(need("GITHUB_OUTPUT"), `url=${base}/console/\n`);
