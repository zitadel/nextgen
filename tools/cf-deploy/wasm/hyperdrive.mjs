import { join } from "node:path";
import { cf, dir, need, run } from "../lifecycle.mjs";

const name = "nextgen-cf-pr-4022-pg";
const database = "preview_cf_pr_4022_454ae7bf";

export function owns(config) {
  return (
    config.name === name &&
    config.origin?.database === database &&
    config.origin.host?.endsWith(".psdb.cloud") &&
    config.origin.port === 5432 &&
    /^[a-f0-9]{32}$/.test(config.id)
  );
}

// Never pass a Postgres password in process arguments, output or error messages.
async function api(method, path, payload) {
  const res = await fetch(
    `https://api.cloudflare.com/client/v4/accounts/${need("CLOUDFLARE_ACCOUNT_ID")}/hyperdrive/configs${path}`,
    {
      method,
      redirect: "error",
      signal: AbortSignal.timeout(45000),
      headers: {
        Authorization: `Bearer ${process.env.CF_HYPERDRIVE_TOKEN || need("CLOUDFLARE_API_TOKEN")}`,
        "Content-Type": "application/json",
      },
      body: payload ? JSON.stringify(payload) : undefined,
    },
  );
  if (res.status === 204 && method === "DELETE") return {};
  const data = await res.json().catch(() => ({}));
  if (!res.ok || !data.success) {
    const code = Number(data.errors?.[0]?.code);
    throw Error(`Preview Hyperdrive ${method} failed (HTTP ${res.status}, code ${code})`);
  }
  return data;
}

async function lookup() {
  for (let page = 1; ; page++) {
    const data = await api("GET", `?page=${page}&per_page=20`);
    const match = data.result.find((config) => config.name === name);
    if (match && !owns(match)) throw Error("Unexpected database for preview Hyperdrive");
    if (match || page >= (data.result_info?.total_pages ?? 1)) return match;
  }
}

export function specification(release, url) {
  const db = new URL(url);
  if (
    release.target !== "preview" ||
    release.name !== "nextgen-cf-pr-4022" ||
    !release.benchmarkHash ||
    release.launcher.VERCEL_GIT_COMMIT_REF !== "cf:pr:4022" ||
    !db.hostname.endsWith(".psdb.cloud") ||
    db.port !== "6432" ||
    db.pathname !== "/postgres" ||
    !db.username ||
    !db.password ||
    db.username === "postgres"
  )
    throw Error("Expected the restricted application role for preview 4022");
  return {
    name,
    caching: { disabled: true },
    origin_connection_limit: 5,
    origin: {
      scheme: "postgres",
      host: db.hostname,
      port: 5432,
      database,
      user: decodeURIComponent(db.username),
      password: decodeURIComponent(db.password),
    },
  };
}

export async function bindHyperdrive(release, url) {
  const spec = specification(release, url);
  const prev = await lookup();
  if (prev && prev.origin.host !== spec.origin.host) throw Error("Unexpected preview cluster");
  const { result } = prev ? await api("PUT", `/${prev.id}`, spec) : await api("POST", "", spec);
  if (
    !owns(result) ||
    result.caching?.disabled !== true ||
    result.origin.user !== spec.origin.user ||
    result.origin.host !== spec.origin.host
  )
    throw Error("Unexpected preview Hyperdrive settings");
  // Rebuild the binding from source with only its ID. No deploy credentials in Vite.
  run(cf, ["build"], { cwd: join(dir, "wasm"), env: { PREVIEW_HYPERDRIVE_ID: result.id } });
}

export async function removeHyperdrive(pr) {
  if (pr !== "4022") return;
  const config = await lookup();
  if (config) await api("DELETE", `/${config.id}`);
}
if (import.meta.main) await lookup();
