/**
 * The cloud console's first-party route to Datadog RUM: the add-on's browser
 * SDK (`apps/cloud-console/src/datadog-rum.ts`) sends its batches to
 * `/telemetry/datadog/api/v2/rum` on the cloud's origin (repo-root
 * `vercel.json`), and the relay forwards each one to the browser intake of the
 * Datadog site the integration names (`DD_SITE`), query and body unchanged.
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
  /** `https://browser-intake-<site>`, or `undefined` when no site is set. */
  intakeOrigin: string | undefined;
  fetch: typeof fetch;
}

/** The intake origin of `DD_SITE`, or `undefined` when it is unset. */
export function rumIntakeOrigin(env: Record<string, string | undefined>): string | undefined {
  const site = env.DD_SITE?.trim();
  return site ? `https://${intakeHost(site)}` : undefined;
}

/**
 * Forwards one RUM batch to Datadog and answers with Datadog's status.
 *
 * @param path - The intake path after `/telemetry/datadog/`, such as `api/v2/rum`.
 */
export async function relayRum(request: Request, path: string, relay: RumRelay): Promise<Response> {
  if (request.method !== "POST" || !FORWARDED.has(path) || !relay.intakeOrigin) {
    return new Response(null, { status: 404 });
  }
  const headers = new Headers();
  const contentType = request.headers.get("content-type");
  if (contentType) headers.set("content-type", contentType);
  // Datadog reads the browser, its version and the device from it.
  const userAgent = request.headers.get("user-agent");
  if (userAgent) headers.set("user-agent", userAgent);

  const response = await relay
    .fetch(`${relay.intakeOrigin}/${path}${new URL(request.url).search}`, {
      method: "POST",
      headers,
      // The SDK may compress the batch (`dd-evp-encoding=deflate`): passed on as bytes.
      body: await request.arrayBuffer(),
    })
    .catch(() => undefined);
  if (!response) return new Response(null, { status: 502 });
  return new Response(null, { status: response.status });
}
