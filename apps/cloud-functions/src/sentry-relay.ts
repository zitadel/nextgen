/**
 * The cloud console's first-party route to Sentry: the add-on's browser SDK
 * (`apps/cloud-console/src/sentry.ts`) sends its envelopes (errors, page load
 * and navigation traces, session replays) to `/telemetry/sentry` on the
 * cloud's origin (repo-root `vercel.json`), its `tunnel`, and the relay
 * forwards each one to the ingest of the project `CONSOLE_SENTRY_DSN` names,
 * body unchanged.
 *
 * Only the body's type and the browser's `User-Agent` go along: no header
 * that carries the visitor's address, so Sentry stores no visitor address
 * and derives no location from it. Only envelopes addressed to that one
 * project are forwarded: anything else answers 400, so the relay is no open
 * proxy to Sentry's ingest. A DSN's key is public by design (it ships in the
 * page), so the relay adds no credential of its own.
 */

/** The project the console reports to, as its DSN names it. */
export interface SentryProject {
  /** `o123.ingest.us.sentry.io`. */
  host: string;
  projectId: string;
  publicKey: string;
}

/** What the relay needs besides the request. */
export interface SentryRelay {
  /** The project envelopes go to; `undefined` turns the relay off. */
  project: SentryProject | undefined;
  fetch: typeof fetch;
}

/**
 * `https://<public key>@<host>/<project id>` as its parts, or `undefined` for
 * anything else.
 */
export function parseDsn(dsn: string | undefined): SentryProject | undefined {
  if (!dsn) return undefined;
  let url: URL;
  try {
    url = new URL(dsn.trim());
  } catch {
    return undefined;
  }
  const projectId = url.pathname.replace(/^\/+|\/+$/g, "");
  if (url.protocol !== "https:" || !url.username || !/^\d+$/.test(projectId)) return undefined;
  return { host: url.host, projectId, publicKey: url.username };
}

/** The project `CONSOLE_SENTRY_DSN` names: the console's build reads the same variable. */
export function sentryProjectFromEnv(
  env: Record<string, string | undefined>,
): SentryProject | undefined {
  return parseDsn(env.CONSOLE_SENTRY_DSN);
}

/** The headers Sentry answers with that tell the SDK to back off. */
const RATE_LIMIT_HEADERS = ["retry-after", "x-sentry-rate-limits"];

/** Forwards one envelope to Sentry and answers with Sentry's status. */
export async function relaySentry(request: Request, relay: SentryRelay): Promise<Response> {
  const project = relay.project;
  if (request.method !== "POST" || !project) return new Response(null, { status: 404 });

  const body = new Uint8Array(await request.arrayBuffer());
  if (!addressedTo(body, project)) return new Response(null, { status: 400 });

  const headers = new Headers({ "content-type": "application/x-sentry-envelope" });
  const userAgent = request.headers.get("user-agent");
  if (userAgent) headers.set("user-agent", userAgent);

  const response = await relay
    .fetch(`https://${project.host}/api/${project.projectId}/envelope/`, {
      method: "POST",
      headers,
      body,
    })
    .catch(() => undefined);
  if (!response) {
    console.warn("sentry relay: Sentry's ingest could not be reached");
    return new Response(null, { status: 502 });
  }
  if (!response.ok) console.warn(`sentry relay: Sentry's ingest answered ${response.status}`);
  const answer = new Headers();
  for (const name of RATE_LIMIT_HEADERS) {
    const value = response.headers.get(name);
    if (value) answer.set(name, value);
  }
  return new Response(null, { status: response.status, headers: answer });
}

/**
 * Whether the envelope's header, its first line, names the relay's project
 * by its DSN, as the SDK writes it when it sends through a tunnel.
 */
function addressedTo(body: Uint8Array, project: SentryProject): boolean {
  const end = body.indexOf(0x0a);
  const first = new TextDecoder().decode(end === -1 ? body : body.subarray(0, end));
  let header: unknown;
  try {
    header = JSON.parse(first);
  } catch {
    return false;
  }
  const dsn =
    typeof header === "object" && header !== null ? (header as { dsn?: unknown }).dsn : undefined;
  const named = parseDsn(typeof dsn === "string" ? dsn : undefined);
  return (
    named !== undefined &&
    named.host === project.host &&
    named.projectId === project.projectId &&
    named.publicKey === project.publicKey
  );
}
