// Edge routing POC (Dec 2026): can a Vercel Routing Middleware pick the cell
// for a project-scoped request, so the Go server no longer routes or relays?
//
// It matches /edge-poc/... only (vercel.json `proxy.matcher`), so no other
// request pays for it. For each request it:
//   1. reads the project from the path (/api/v1/projects/{id}/..., /oauth/{id}/...,
//      /idp/{slug}/callback?state={id}.{rnd}),
//   2. finds the project's cell: instance memory (30 s) -> Vercel Runtime Cache
//      (tag placement-{id}) -> the placement endpoint of the stub cells,
//   3. rewrites to /edge-poc-cell/{cell}/... (vercel.json sends that to the
//      cell's service) with a key header the cell requires.
//
// It is a package of its own outside the pnpm workspace (package.json, .npmrc
// ignore-workspace): its install must stay in this directory.

import { getCache, next, rewrite, waitUntil } from "@vercel/functions";

const PREFIX = "/edge-poc";
const CELL_PREFIX = "/edge-poc-cell/";
const ORIGIN = "/edge-poc-origin/placements/";
const CELLS = new Set(["eu1", "us1"]);
const PROJECT_ID = /^proj_[0-9A-Z]{26}$/;

// POC only: not a secret. A real deployment reads it from the environment.
const EDGE_KEY = process.env.EDGE_POC_KEY || "edge-poc-not-a-secret";

const MEMO_TTL_MS = 30_000;
const MEMO_MAX = 10_000;
const REFRESH_AFTER_MS = 300_000;

const memo = new Map();

const deploymentScope =
  process.env.VERCEL_ENV === "production" ? "prod" : process.env.VERCEL_DEPLOYMENT_ID || "local";
const cache = getCache({ namespace: `edge-poc:${deploymentScope}` });

function cacheImpl() {
  if (globalThis[Symbol.for("@vercel/request-context")]?.get?.()?.cache) return "request-context";
  if (process.env.RUNTIME_CACHE_ENDPOINT && process.env.RUNTIME_CACHE_HEADERS) return "runtime";
  return "in-memory";
}

function projectOf(rest, url) {
  const parts = rest.split("/").filter(Boolean);
  if (parts[0] === "api" && parts[1] === "v1" && parts[2] === "projects") return parts[3];
  if (parts[0] === "oauth") return parts[1];
  if (parts[0] === "idp" && parts[2] === "callback") return (url.searchParams.get("state") || "").split(".")[0];
  return undefined;
}

function continentCell(request) {
  const continent = request.headers.get("x-vercel-ip-continent") || "";
  return continent === "NA" || continent === "SA" ? "us1" : "eu1";
}

async function fromOrigin(id, request) {
  const headers = new Headers({ "x-zitadel-placement-key": EDGE_KEY });
  // Preview deployments sit behind Deployment Protection: pass the caller's
  // access through to our own fetch.
  for (const name of ["cookie", "x-vercel-protection-bypass"]) {
    const value = request.headers.get(name);
    if (value) headers.set(name, value);
  }
  const response = await fetch(new URL(ORIGIN + id, request.url), { headers, cache: "no-store" });
  if (response.status === 404) return null;
  if (!response.ok) throw new Error(`placement origin answered ${response.status}`);
  const body = await response.json();
  if (!CELLS.has(body.cell)) throw new Error("placement origin answered an unknown cell");
  return body.cell;
}

async function refresh(id, request) {
  const cell = await fromOrigin(id, request);
  if (!cell) return null;
  await cache.set(id, { cell, fetchedAt: Date.now() }, { ttl: 86_400, tags: [`placement-${id}`, "placements"] });
  return cell;
}

function remember(id, cell) {
  if (memo.size >= MEMO_MAX) memo.delete(memo.keys().next().value);
  memo.set(id, { cell, until: Date.now() + MEMO_TTL_MS });
}

// Returns { cell, lookup } where lookup is memo | runtime | origin | fallback | unknown.
async function placement(id, request, url) {
  const nomemo = url.searchParams.has("nomemo");
  const nocache = url.searchParams.has("nocache");
  if (!nomemo && !nocache) {
    const hit = memo.get(id);
    if (hit && hit.until > Date.now()) return { cell: hit.cell, lookup: "memo" };
  }
  try {
    if (!nocache) {
      const entry = await cache.get(id);
      if (entry && CELLS.has(entry.cell)) {
        if (Date.now() - entry.fetchedAt > REFRESH_AFTER_MS) waitUntil(refresh(id, request).catch(() => {}));
        remember(id, entry.cell);
        return { cell: entry.cell, lookup: "runtime" };
      }
    }
    const cell = await refresh(id, request);
    if (!cell) return { cell: null, lookup: "unknown" };
    remember(id, cell);
    return { cell, lookup: "origin" };
  } catch (error) {
    console.error("edge-poc placement lookup failed", String(error));
    return { cell: continentCell(request), lookup: "fallback" };
  }
}

function json(body, status, started, extra = {}) {
  return Response.json(body, {
    status,
    headers: {
      "cache-control": "no-store",
      "x-edge-poc-region": process.env.VERCEL_REGION || "",
      "x-edge-poc-ms": (performance.now() - started).toFixed(2),
      ...extra,
    },
  });
}

export default async function proxy(request) {
  const started = performance.now();
  const url = new URL(request.url);

  // The rewrite below targets /edge-poc-cell/...; tell whether the middleware
  // runs again on its own rewrite, and let it through untouched.
  if (url.pathname.startsWith(CELL_PREFIX)) {
    return next({ headers: { "x-edge-poc-mw-saw-cell-path": "1" } });
  }

  const rest = url.pathname.slice(PREFIX.length) || "/";

  if (rest === "/__probe") {
    return json({ region: process.env.VERCEL_REGION || null, cache: cacheImpl(), scope: deploymentScope }, 200, started);
  }

  if (rest.startsWith("/__expire/")) {
    const id = rest.slice("/__expire/".length);
    if (!PROJECT_ID.test(id)) return json({ code: "edge.bad_project" }, 400, started);
    const t = performance.now();
    await cache.expireTag(`placement-${id}`);
    memo.delete(id);
    return json({ expired: `placement-${id}`, ms: Number((performance.now() - t).toFixed(2)) }, 200, started);
  }

  const id = projectOf(rest, url);
  if (!id || !PROJECT_ID.test(id)) {
    return json({ code: "edge.no_project", detail: "not a project-scoped path" }, 404, started);
  }

  const lookupStarted = performance.now();
  const { cell, lookup } = await placement(id, request, url);
  const lookupMs = (performance.now() - lookupStarted).toFixed(2);
  if (!cell) {
    return json({ code: "project.not_found" }, 404, started, { "x-edge-poc-lookup": lookup, "x-edge-poc-lookup-ms": lookupMs });
  }

  // Forward the caller's headers, minus anything claiming to come from us.
  const forwarded = new Headers();
  for (const [name, value] of request.headers) {
    if (!name.startsWith("x-zitadel-edge-")) forwarded.set(name, value);
  }
  forwarded.set("x-zitadel-edge-key", EDGE_KEY);
  forwarded.set("x-zitadel-edge-cell", cell);

  const target = new URL(`${CELL_PREFIX}${cell}${rest}${url.search}`, url);
  return rewrite(target, {
    request: { headers: forwarded },
    headers: {
      "x-edge-poc-region": process.env.VERCEL_REGION || "",
      "x-edge-poc-ms": (performance.now() - started).toFixed(2),
      "x-edge-poc-lookup": lookup,
      "x-edge-poc-lookup-ms": lookupMs,
      "x-edge-poc-cache-impl": cacheImpl(),
      "x-edge-poc-cell": cell,
    },
  });
}
