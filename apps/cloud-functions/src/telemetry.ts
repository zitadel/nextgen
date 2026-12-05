/**
 * The cloud's product analytics relay: the CLI, the console (self-hosted
 * builds included) and the server's service ping post their Mixpanel events
 * to `/telemetry/mixpanel/*` on the cloud's origin (repo-root `vercel.json`).
 * The relay forwards each request to Mixpanel's EU API unchanged and answers
 * with Mixpanel's answer, so every sender behaves as it did behind the plain
 * rewrite this replaces.
 *
 * While `DATADOG_PRODUCT_ANALYTICS_APPLICATION_ID` names a Datadog
 * application, the relay also copies each tracked event to Datadog Product
 * Analytics as a server-side event, after the answer, with the Datadog API
 * key the Vercel integration sets. No sender holds that key, and no sender
 * changes. The copy is a trial of Product Analytics beside Mixpanel; a copy
 * that fails is dropped and never changes what the sender sees.
 */

/** Mixpanel's API for EU projects, where the CLI's and the console's projects live. */
export const MIXPANEL_EU_ORIGIN = "https://api-eu.mixpanel.com";

/** Where Datadog Product Analytics takes server-side events, and how to authenticate. */
export interface ProductAnalyticsMirror {
  /** `https://browser-intake-<site>/api/v2/prodlytics`. */
  endpoint: string;
  apiKey: string;
  applicationId: string;
}

/** What the relay needs besides the request: where to forward, where to copy, and how to send. */
export interface TelemetryRelay {
  mixpanelOrigin: string;
  /** Absent: events go to Mixpanel only. */
  mirror?: ProductAnalyticsMirror;
  fetch: typeof fetch;
  /** Runs a task after the response is sent (Next's `after` on Vercel). */
  defer(task: () => Promise<void>): void;
}

/** One Mixpanel event, as its track API takes it. */
interface MixpanelEvent {
  event: string;
  properties?: Record<string, unknown>;
}

/** One Product Analytics server-side event (Datadog API reference, "Send server-side events"). */
export interface ServerSideEvent {
  type: "server";
  application: { id: string };
  event: { name: string };
  usr: { id: string };
  [attribute: string]: unknown;
}

/**
 * The mirror the environment names, or `undefined` when it names none: the
 * application id is the switch, and the Datadog integration's `DD_API_KEY` and
 * `DD_SITE` say how to reach it.
 */
export function mirrorFromEnv(
  env: Record<string, string | undefined>,
): ProductAnalyticsMirror | undefined {
  const applicationId = env.DATADOG_PRODUCT_ANALYTICS_APPLICATION_ID?.trim();
  const apiKey = env.DD_API_KEY?.trim();
  const site = env.DD_SITE?.trim();
  if (!applicationId || !apiKey || !site) return undefined;
  return { endpoint: `https://${intakeHost(site)}/api/v2/prodlytics`, apiKey, applicationId };
}

/**
 * The browser intake host of a Datadog site: `datadoghq.eu` takes
 * `browser-intake-datadoghq.eu`, `us3.datadoghq.com` takes
 * `browser-intake-us3-datadoghq.com`.
 */
export function intakeHost(site: string): string {
  const labels = site.split(".");
  return labels.length > 2
    ? `browser-intake-${labels[0]}-${labels.slice(1).join(".")}`
    : `browser-intake-${site}`;
}

/**
 * Forwards one request to Mixpanel and answers with Mixpanel's answer. A track
 * request is copied to Product Analytics afterwards, when a mirror is set.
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

  const response = await relay
    .fetch(`${relay.mixpanelOrigin}/${path}${url.search}`, {
      method: request.method,
      headers,
      body,
    })
    .catch(() => undefined);

  const mirror = relay.mirror;
  if (mirror && isTrack(path)) {
    const events = mixpanelEvents(url.searchParams, body, contentType);
    if (events.length > 0) relay.defer(() => copyToProductAnalytics(events, mirror, relay.fetch));
  }

  if (!response) return new Response("0", { status: 502 });
  return new Response(response.body, {
    status: response.status,
    headers: { "content-type": response.headers.get("content-type") ?? "text/plain" },
  });
}

function isTrack(path: string): boolean {
  return path.replace(/\/+$/, "") === "track";
}

/**
 * The events in a track request: Mixpanel's `data` parameter, from a
 * form-encoded body or the query, as JSON (the console) or base64-encoded JSON
 * (Mixpanel's Node library, which the CLI uses). One event or a batch. A body
 * the relay cannot read yields none: Mixpanel still gets it as sent.
 */
export function mixpanelEvents(
  query: URLSearchParams,
  body: string | undefined,
  contentType: string | null,
): MixpanelEvent[] {
  const form =
    body && (contentType ?? "").includes("application/x-www-form-urlencoded")
      ? new URLSearchParams(body)
      : undefined;
  const data = form?.get("data") ?? query.get("data") ?? (form ? undefined : body);
  if (!data) return [];
  const parsed = parseData(data);
  const list = Array.isArray(parsed) ? parsed : [parsed];
  return list.filter(
    (item): item is MixpanelEvent =>
      typeof item === "object" &&
      item !== null &&
      typeof (item as MixpanelEvent).event === "string",
  );
}

function parseData(data: string): unknown {
  const text = data.trim();
  try {
    if (text.startsWith("[") || text.startsWith("{")) return JSON.parse(text);
    return JSON.parse(Buffer.from(text, "base64").toString("utf8"));
  } catch {
    return undefined;
  }
}

/** Mixpanel's own fields that Product Analytics has no use for. */
const DROPPED = new Set(["token", "distinct_id", "$user_id", "time"]);

/**
 * One Mixpanel event as a Product Analytics server-side event, or `undefined`
 * when it names no one. The person is the user hash where the sender had a
 * sign-in (`$user_id`, ADR 096), else the install's or the browser's random id
 * (`$device_id`), else `distinct_id`. Every other property is kept, its `$`
 * dropped (`$insert_id` becomes `insert_id`), so reports split by the same
 * names as in Mixpanel.
 */
export function toServerSideEvent(
  event: MixpanelEvent,
  applicationId: string,
): ServerSideEvent | undefined {
  const properties = event.properties ?? {};
  const user = [properties.$user_id, properties.$device_id, properties.distinct_id].find(
    (value): value is string => typeof value === "string" && value.length > 0,
  );
  if (!user) return undefined;
  const attributes: Record<string, unknown> = {};
  for (const [key, value] of Object.entries(properties)) {
    if (DROPPED.has(key)) continue;
    attributes[key.replace(/^\$/, "")] = value;
  }
  return {
    ...attributes,
    type: "server",
    application: { id: applicationId },
    event: { name: event.event },
    usr: { id: user },
  };
}

async function copyToProductAnalytics(
  events: MixpanelEvent[],
  mirror: ProductAnalyticsMirror,
  send: typeof fetch,
): Promise<void> {
  const copies = events
    .map((event) => toServerSideEvent(event, mirror.applicationId))
    .filter((event): event is ServerSideEvent => event !== undefined);
  const results = await Promise.allSettled(
    copies.map((copy) =>
      send(mirror.endpoint, {
        method: "POST",
        headers: { "content-type": "application/json", "DD-API-KEY": mirror.apiKey },
        body: JSON.stringify(copy),
      }),
    ),
  );
  const failed = results.filter(
    (result) => result.status === "rejected" || !result.value.ok,
  ).length;
  // Counts only: an event's properties stay out of the logs.
  if (failed > 0)
    console.warn(`telemetry relay: ${failed} of ${copies.length} Product Analytics copies failed`);
}
