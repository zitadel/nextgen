/**
 * The cloud's product analytics relay: the CLI, the console (self-hosted
 * builds included) and the server's service ping post their Mixpanel events
 * to `/telemetry/mixpanel/*` on the cloud's origin (repo-root `vercel.json`).
 * The relay forwards each request to Mixpanel's EU API unchanged and answers
 * with Mixpanel's answer, so every sender behaves as it did behind the plain
 * rewrite this replaces.
 */

/** Mixpanel's API for EU projects, where the CLI's and the console's projects live. */
export const MIXPANEL_EU_ORIGIN = "https://api-eu.mixpanel.com";

/** What the relay needs besides the request: where to forward, and how to send. */
export interface TelemetryRelay {
  mixpanelOrigin: string;
  fetch: typeof fetch;
}

/**
 * Forwards one request to Mixpanel and answers with Mixpanel's answer.
 *
 * @param path - The Mixpanel path after `/telemetry/mixpanel/`, such as `track`.
 */
export async function relayMixpanel(
  request: Request,
  path: string,
  relay: TelemetryRelay,
): Promise<Response> {
  const url = new URL(request.url);
  const body =
    request.method === "GET" || request.method === "HEAD" ? undefined : await request.text();
  const headers = new Headers();
  const contentType = request.headers.get("content-type");
  if (contentType) headers.set("content-type", contentType);
  // Mixpanel stores the sender's User-Agent with each event, as it did behind
  // the plain rewrite. Nothing that carries the client's address is passed on.
  const userAgent = request.headers.get("user-agent");
  if (userAgent) headers.set("user-agent", userAgent);

  const response = await relay
    .fetch(`${relay.mixpanelOrigin}/${path}${url.search}`, {
      method: request.method,
      headers,
      body,
    })
    .catch(() => undefined);

  if (!response) return new Response("0", { status: 502 });
  return new Response(response.body, {
    status: response.status,
    headers: { "content-type": response.headers.get("content-type") ?? "text/plain" },
  });
}
