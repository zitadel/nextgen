import { spawnSync } from "node:child_process";
import { createHmac } from "node:crypto";
import { join } from "node:path";

export const lifetime = 72 * 3600 * 1000;
export const cf = join(import.meta.dirname, "node_modules/.bin/cf");
export const dir = join(import.meta.dirname, "dist");
export const launcher = join(dir, "api/image/launcher");
export const workerPattern = /^nextgen-cf-pr-([1-9]\d{0,9})$/;

export function need(name) {
  const value = process.env[name];
  if (!value) throw new Error(`Missing ${name}`);
  return value;
}

export function workers(name) {
  return {
    gateway: name,
    public: `${name}-public`,
    console: `${name}-console`,
    api: `${name}-api`,
  };
}

export function preview(pr) {
  if (!/^[1-9]\d{0,9}$/.test(pr)) throw new Error("Invalid PR number");
  return { name: `nextgen-cf-pr-${pr}`, ref: `cf:pr:${pr}`, rolePrefix: `ng_cf_pr_${pr}_` };
}

// The environment can declare one externally configured Access exception.
// This only changes smoke tests, never the Cloudflare policy or Worker.
export function accessHeaders(release, publicHost = process.env.CF_PUBLIC_PREVIEW_HOST) {
  if (release.target === "preview" && publicHost && release.host === publicHost) return undefined;
  return {
    "CF-Access-Client-Id": need("CF_ACCESS_CLIENT_ID"),
    "CF-Access-Client-Secret": need("CF_ACCESS_CLIENT_SECRET"),
  };
}

export function releaseTag(input) {
  if (
    !/^v?(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-[0-9A-Za-z]+(?:[.-][0-9A-Za-z]+)*)?$/.test(
      input,
    )
  ) {
    throw new Error("Expected an exact release tag or version");
  }
  return input.startsWith("v") ? input : `v${input}`;
}

export function plan({ target, pr, subdomain, version, sha, run, attempt }, now = Date.now()) {
  if (
    typeof subdomain !== "string" ||
    !/^[a-z0-9][a-z0-9-]{0,61}$/.test(subdomain) ||
    !/^[a-f0-9]{40}$/.test(sha) ||
    !/^[1-9]\d*$/.test(run) ||
    !/^[1-9]\d*$/.test(attempt)
  )
    throw new Error("Invalid deployment metadata");
  const ephemeral = target === "preview";
  if (!ephemeral && !["qa", "production"].includes(target)) throw new Error("Unknown environment");
  const { name, ref } = ephemeral
    ? preview(pr)
    : {
        name: `nextgen-cf-${target}`,
        ref: target === "qa" ? "main" : `refs/tags/${releaseTag(version)}`,
      };
  const host = `${name}.${subdomain}.workers.dev`;
  const base = `https://${host}`;
  return {
    target,
    name,
    workers: workers(name),
    host,
    slot: [sha, run, attempt].join("-"),
    expires: ephemeral ? now + lifetime : 0,
    launcher: {
      // The launcher's production mode serves a fixed database. QA has its own URLs.
      VERCEL_ENV: ephemeral ? "preview" : "production",
      VERCEL_GIT_COMMIT_REF: ref,
      VERCEL_GIT_COMMIT_SHA: sha,
      VERCEL_BRANCH_URL: host,
      VERCEL_PROJECT_PRODUCTION_URL: host,
      VERCEL_URL: host,
      NEXTGEN_SERVER_PUBLIC_BASE: base,
      NEXTGEN_SERVER_CONSOLE_ORIGINS: base,
      MASTER_KEY_ID: name,
    },
  };
}

export function previewKey(seed, ref) {
  if (Buffer.from(seed, "base64").length !== 32)
    throw new Error("Expected a base64-encoded 32-byte preview seed");
  const k = createHmac("sha256", Buffer.from(seed, "base64")).update(ref).digest("base64url");
  return Buffer.from(JSON.stringify({ kty: "oct", alg: "A256KW", use: "enc", k })).toString(
    "base64",
  );
}

// Never propagate service tokens, the preview seed or an unrelated database
// credential to children. Captured stderr can contain a DSN or a role password.
export function run(file, args, { env = {}, cwd, input, quiet = false } = {}) {
  const result = spawnSync(file, args, {
    cwd,
    input,
    encoding: "utf8",
    maxBuffer: 16 * 1024 * 1024,
    env: { PATH: process.env.PATH, HOME: process.env.HOME, CI: "true", ...env },
    stdio: quiet ? "pipe" : "inherit",
  });
  if (result.status !== 0)
    throw new Error(`${file} ${args[0]} failed (${result.error?.code ?? result.status})`);
  return result;
}

export function cloudflare(args, options = {}) {
  return run(cf, args, {
    env: {
      CLOUDFLARE_ACCOUNT_ID: need("CLOUDFLARE_ACCOUNT_ID"),
      CLOUDFLARE_API_TOKEN: need("CLOUDFLARE_API_TOKEN"),
    },
    ...options,
  });
}

export function pscale(action, ...args) {
  const result = run(
    "pscale",
    ["role", action, "preview", "main", ...args, "--org", "zitadel", "--format", "json"],
    {
      quiet: true,
      env: {
        PLANETSCALE_SERVICE_TOKEN: need("PLANETSCALE_SERVICE_TOKEN"),
        PLANETSCALE_SERVICE_TOKEN_ID: need("PLANETSCALE_SERVICE_TOKEN_ID"),
      },
    },
  );
  if (action !== "delete") return JSON.parse(result.stdout);
}
