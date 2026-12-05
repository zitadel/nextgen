/**
 * The cloud console's first-party route to Datadog RUM: the add-on's browser
 * SDK (`apps/cloud-console/src/datadog-rum.ts`) sends its batches to
 * `/telemetry/datadog/api/v2/rum` on the cloud's origin (repo-root
 * `vercel.json`), and the relay forwards each one to the browser intake of the
 * Datadog site the integration names (`DD_SITE`), body unchanged.
 *
 * The browser holds no Datadog credential: the relay signs each batch with the
 * RUM client token in `DATADOG_RUM_CLIENT_TOKEN` in place of whatever
 * `dd-api-key` the SDK sent. The browser intake takes client tokens only: it
 * answers 403 to an API key such as the integration's `DD_API_KEY`.
 *
 * Only the body's type and the browser's `User-Agent` go along: no header that
 * carries the visitor's address, so Datadog derives no location from it and
 * stores the relay's address, not the visitor's. Only the RUM track is
 * forwarded; any other path answers 404, so the relay is no open proxy to the
 * intake.
 */

import { intakeHost } from "./telemetry";

/** The intake paths the relay forwards: RUM events, and nothing else. */
const FORWARDED = new Set(["api/v2/rum"]);

/** What the relay needs besides the request. */
export interface RumRelay {
  /** Where batches go and the key that signs them; `undefined` turns the relay off. */
  intake: RumIntake | undefined;
  fetch: typeof fetch;
}

/** The browser intake of a Datadog site, and the client token the relay signs with. */
export interface RumIntake {
  /** `https://browser-intake-<site>`. */
  origin: string;
  /** A Datadog client token (`pub…`), never an API key. */
  clientToken: string;
}

/** The site the console's build falls back to as well (`apps/cloud-console/vite.ts`). */
const DEFAULT_SITE = "datadoghq.eu";

/**
 * The intake `DD_SITE` names (`datadoghq.eu` when unset, as the console
 * assumes) and the client token `DATADOG_RUM_CLIENT_TOKEN` holds, or
 * `undefined` without one.
 */
export function rumIntakeFromEnv(env: Record<string, string | undefined>): RumIntake | undefined {
  const site = env.DD_SITE?.trim() || DEFAULT_SITE;
  const clientToken = env.DATADOG_RUM_CLIENT_TOKEN?.trim();
  // The console's switch is the relay's too: unset, neither runs.
  if (!env.CONSOLE_DATADOG_RUM_APPLICATION_ID?.trim()) return undefined;
  return clientToken ? { origin: `https://${intakeHost(site)}`, clientToken } : undefined;
}

/**
 * Forwards one RUM batch to Datadog and answers with Datadog's status.
 *
 * @param path - The intake path after `/telemetry/datadog/`, such as `api/v2/rum`.
 */
export async function relayRum(request: Request, path: string, relay: RumRelay): Promise<Response> {
  const intake = relay.intake;
  if (request.method !== "POST" || !FORWARDED.has(path) || !intake) {
    return new Response(null, { status: 404 });
  }
  const headers = new Headers();
  const contentType = request.headers.get("content-type");
  if (contentType) headers.set("content-type", contentType);
  // Datadog reads the browser, its version and the device from it.
  const userAgent = request.headers.get("user-agent");
  if (userAgent) headers.set("user-agent", userAgent);

  const query = new URL(request.url).searchParams;
  query.set("dd-api-key", intake.clientToken);

  const response = await relay
    .fetch(`${intake.origin}/${path}?${query}`, {
      method: "POST",
      headers,
      // The SDK may compress the batch (`dd-evp-encoding=deflate`): passed on as bytes.
      body: await request.arrayBuffer(),
    })
    .catch(() => undefined);
  if (!response) {
    console.warn("rum relay: the Datadog intake could not be reached");
    return new Response(null, { status: 502 });
  }
  // The intake's status, never the token or the batch: a refused token shows
  // up in the function's logs, which the browser's console does not reach.
  if (!response.ok) console.warn(`rum relay: the Datadog intake answered ${response.status}`);
  return new Response(null, { status: response.status });
}
