// Checks of the app the agent changed, made inside the container over HTTP:
// the host cannot reach the app's dev server, and the app must not reach the
// host's results. Each check starts the app if it is not answering yet.
import { spawn } from "node:child_process";
import { openSync } from "node:fs";
import { join } from "node:path";

export interface AppCheckSpec {
  readonly check: string;
  readonly [parameter: string]: unknown;
}

export interface CheckResult {
  readonly name: string;
  readonly status: "pass" | "fail" | "pending";
  readonly evidence: string;
}

const APP = "http://localhost:3000";
const START_TIMEOUT_MS = 4 * 60 * 1000;

const sleep = (ms: number): Promise<void> => new Promise((resolve) => setTimeout(resolve, ms));

async function answering(): Promise<boolean> {
  try {
    await fetch(APP, { signal: AbortSignal.timeout(3_000) });
    return true;
  } catch {
    return false;
  }
}

/** Start `npm run dev` on port 3000, detached, logging to /out/app.log, and wait until it answers. */
async function ensureApp(work: string, out: string): Promise<void> {
  if (await answering()) {
    return;
  }
  const log = openSync(join(out, "app.log"), "a");
  spawn("bash", ["-lc", "npm run dev -- --port 3000"], {
    cwd: work,
    detached: true,
    stdio: ["ignore", log, log],
    env: { ...process.env, PORT: "3000" },
  }).unref();
  const deadline = Date.now() + START_TIMEOUT_MS;
  while (Date.now() < deadline) {
    if (await answering()) {
      return;
    }
    await sleep(2_000);
  }
  throw new Error("the app did not answer on port 3000 within 4 minutes (see app.log)");
}

const result = (name: string, passed: boolean, evidence: string): CheckResult => ({
  name,
  status: passed ? "pass" : "fail",
  evidence,
});

/**
 * The MCP server is protected the way the MCP spec asks: a call without a
 * token answers 401 with `WWW-Authenticate: Bearer resource_metadata=…`, and
 * that document names the resource and an authorization server.
 */
async function mcpProtected(spec: AppCheckSpec): Promise<ReadonlyArray<CheckResult>> {
  const path = typeof spec.path === "string" ? spec.path : "/mcp";
  const response = await fetch(`${APP}${path}`, {
    method: "POST",
    headers: { "content-type": "application/json", accept: "application/json, text/event-stream" },
    body: JSON.stringify({ jsonrpc: "2.0", id: 1, method: "tools/list", params: {} }),
  });
  const challenge = response.headers.get("www-authenticate") ?? "";
  const metadataUrl = /resource_metadata="([^"]+)"/.exec(challenge)?.[1];
  const results = [
    result(
      `${path} refuses a call without a token`,
      response.status === 401,
      `answered ${response.status}`,
    ),
    result(
      "the challenge points at its protected-resource metadata",
      metadataUrl !== undefined,
      challenge || "no header",
    ),
  ];
  if (metadataUrl === undefined) {
    return results;
  }
  // The metadata URL names the app's public origin; inside the container it is localhost:3000.
  const local = new URL(metadataUrl);
  const metadata = await fetch(`${APP}${local.pathname}`)
    .then(
      (answer) => answer.json() as Promise<{ resource?: string; authorization_servers?: string[] }>,
    )
    .catch(() => ({}) as { resource?: string; authorization_servers?: string[] });
  return [
    ...results,
    result(
      "the metadata names the MCP server as its resource",
      typeof metadata.resource === "string" && metadata.resource.endsWith(path),
      `resource = ${JSON.stringify(metadata.resource)}`,
    ),
    result(
      "the metadata names a Zitadel issuer as its authorization server",
      (metadata.authorization_servers ?? []).some((server) => /\/oauth(\/|$)/.test(server)),
      `authorization_servers = ${JSON.stringify(metadata.authorization_servers)}`,
    ),
  ];
}

/** The app's pages still work: each path answers below 500. */
async function stillWorks(spec: AppCheckSpec): Promise<ReadonlyArray<CheckResult>> {
  const paths = typeof spec.paths === "string" ? spec.paths.split(",") : ["/"];
  return Promise.all(
    paths.map(async (path) => {
      const response = await fetch(`${APP}${path}`, { redirect: "manual" });
      return result(`${path} still answers`, response.status < 500, `answered ${response.status}`);
    }),
  );
}

const CHECKS: Readonly<
  Record<string, (spec: AppCheckSpec) => Promise<ReadonlyArray<CheckResult>>>
> = {
  "mcp-protected": mcpProtected,
  "still-works": stillWorks,
};

export async function runAppCheck(
  spec: AppCheckSpec,
  work: string,
  out: string,
): Promise<ReadonlyArray<CheckResult>> {
  const check = CHECKS[spec.check];
  if (check === undefined) {
    return [result(spec.check, false, `no app check named ${spec.check}`)];
  }
  try {
    await ensureApp(work, out);
    return await check(spec);
  } catch (error) {
    return [result(spec.check, false, error instanceof Error ? error.message : String(error))];
  }
}
