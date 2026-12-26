/**
 * The cloud's product analytics relay: the CLI, the console (self-hosted
 * builds included) and the server's service ping post their Mixpanel events
 * to `/telemetry/mixpanel/*` on the cloud's origin (repo-root `vercel.json`).
 * The relay forwards the operations and the query parameters those senders use
 * to Mixpanel's EU API, and answers as plain text.
 */

/** Mixpanel's API for EU projects, where the CLI's and the console's projects live. */
export const MIXPANEL_EU_ORIGIN = "https://api-eu.mixpanel.com";

/** Mixpanel's operations that our senders call: events, and the CLI's install profiles. */
const OPERATIONS = ["track", "engage"];

/** The query parameters our senders use. */
const PARAMETERS = ["data", "ip", "verbose"];

/** What the relay needs besides the request: where to forward, and how to send. */
export interface TelemetryRelay {
  mixpanelOrigin: string;
  fetch: typeof fetch;
}

/**
 * Forwards one request to Mixpanel and answers with Mixpanel's status and body,
 * always as plain text.
 *
 * @param path - The Mixpanel path after `/telemetry/mixpanel/`, such as `track`.
 */
export async function relayMixpanel(
  request: Request,
  path: string,
  relay: TelemetryRelay,
): Promise<Response> {
  if (!OPERATIONS.includes(path)) return new Response("0", { status: 404 });

  const query = new URL(request.url).searchParams;
  const forwarded = new URLSearchParams();
  for (const name of PARAMETERS) {
    const value = query.get(name);
    if (value !== null) forwarded.set(name, value);
  }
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
    .fetch(`${relay.mixpanelOrigin}/${path}?${forwarded}`, {
      method: request.method,
      headers,
      body,
      redirect: "error",
    })
    .catch(() => undefined);

  if (!response) return new Response("0", { status: 502 });
  return new Response(response.body, {
    status: response.status,
    headers: {
      "content-type": "text/plain; charset=utf-8",
      "x-content-type-options": "nosniff",
    },
  });
}
