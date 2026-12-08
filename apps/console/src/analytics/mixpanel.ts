/**
 * Everything the console knows about Mixpanel (Console ADR 0008): the
 * endpoint, the projects, the shape of a request and the browser's id. Only
 * `./send` calls it, once it has decided that this page sends analytics, so another destination replaces this file and nothing else
 * in the console.
 *
 * It is one request per event to Mixpanel's track API, written here instead
 * of taken from Mixpanel's browser library, which would bring autocapture and
 * session recording into the console.
 */

import type { AnalyticsProperties } from "./send";

/**
 * The hosted cloud's proxy to Mixpanel's EU track API (`/telemetry/mixpanel/*`
 * in the repo-root vercel.json), the one the CLI sends through. A self-hosted
 * console reaches it across origins, which its Content-Security-Policy allows
 * (`analyticsOrigin` in apps/api/internal/staticui/console/console.go).
 */
export const MIXPANEL_ENDPOINT = "https://preview.zitadel.com/telemetry/mixpanel/track";

/**
 * The Mixpanel projects the CLI sends to (apps/cli/src/lib/telemetry/config.ts).
 * A project token is write-only: it ingests events and reads nothing back, so
 * it is safe in a bundle anyone can download.
 */
const PROJECT_TOKENS = {
  production: "76dd7b7a353e3c5d83cf04d4244f5424",
  development: "0fb432b08a9797b87b0eebcbee11706e",
};

/** Holds the browser's random id, written only when an event is sent. */
export const DEVICE_ID_STORAGE_KEY = "zitadel.console.analytics-id";

/** Holds the hash of the person the browser's id was last sent with. */
export const DEVICE_USER_STORAGE_KEY = "zitadel.console.analytics-user";

/** What storage would hold, kept for the page when storage is unavailable. */
const fallback: { id?: string; user?: string } = {};

/**
 * A random id as 32 hex characters. Not `crypto.randomUUID`, which a browser
 * has only on a page served securely: a self-hosted console on plain HTTP
 * would send nothing.
 */
function randomId(): string {
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  return Array.from(bytes, (byte) => byte.toString(16).padStart(2, "0")).join("");
}

/**
 * The browser's id for an event of `user`, the hash of who is signed in.
 * Mixpanel ties an id to the first person it arrives with, for good, so the
 * id is replaced once that person signs out or another signs in: what the
 * next person does in this browser is not counted as the last one's.
 */
function deviceId(user: string | undefined): string {
  try {
    const linked = localStorage.getItem(DEVICE_USER_STORAGE_KEY) ?? undefined;
    let id = localStorage.getItem(DEVICE_ID_STORAGE_KEY);
    if (!id || (linked && linked !== user)) {
      id = randomId();
      localStorage.setItem(DEVICE_ID_STORAGE_KEY, id);
      localStorage.removeItem(DEVICE_USER_STORAGE_KEY);
    }
    if (user) localStorage.setItem(DEVICE_USER_STORAGE_KEY, user);
    return id;
  } catch {
    if (!fallback.id || (fallback.user && fallback.user !== user)) fallback.id = randomId();
    fallback.user = user;
    return fallback.id;
  }
}

/**
 * Posts one event to `project`. An event that carries `user_hash`, the hash
 * of the person signed in, is keyed by it; any other by the browser's id. The
 * hash reaches Mixpanel in its identity fields, not under that name, as from
 * the CLI (ADR 096). Never throws and never waits: a failed delivery is
 * dropped.
 */
export function postToMixpanel(
  project: keyof typeof PROJECT_TOKENS,
  event: string,
  { user_hash, ...properties }: AnalyticsProperties,
): void {
  try {
    const user = typeof user_hash === "string" && user_hash ? user_hash : undefined;
    const device = deviceId(user);
    const payload = {
      event,
      properties: {
        token: PROJECT_TOKENS[project],
        time: Date.now(),
        // With both ids on one event Mixpanel joins the browser to the person.
        distinct_id: user ?? device,
        $device_id: device,
        ...(user ? { $user_id: user } : {}),
        // Mixpanel drops a second event with the same id, so a retried
        // request counts once.
        $insert_id: randomId(),
        $screen_width: window.screen.width,
        $screen_height: window.screen.height,
        ...properties,
      },
    };
    // A form-encoded body needs no preflight, which the proxy does not answer
    // for JSON. `ip=0`: no location is derived from the request's address.
    // No `Referer`, which would name the console's origin, a self-hosted
    // server's address. Chromium still names it in `Origin` on a POST.
    void fetch(`${MIXPANEL_ENDPOINT}?ip=0`, {
      method: "POST",
      body: new URLSearchParams({ data: JSON.stringify([payload]) }),
      mode: "no-cors",
      credentials: "omit",
      referrerPolicy: "no-referrer",
      keepalive: true,
    }).catch(() => undefined);
  } catch {
    // Analytics must never break the page.
  }
}
