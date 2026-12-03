/**
 * Everything the console knows about Mixpanel (Console ADR 0008): the
 * endpoint, the projects, the shape of a request, the browser's id and the
 * person's hash. Only `./send` calls it, once it has decided that this page
 * sends analytics, so another destination replaces this file and nothing else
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

/** Kept for the page when storage is unavailable, so one visit is still one visitor. */
let fallbackDeviceId: string | undefined;

function deviceId(): string {
  try {
    const stored = localStorage.getItem(DEVICE_ID_STORAGE_KEY);
    if (stored) return stored;
    const minted = crypto.randomUUID();
    localStorage.setItem(DEVICE_ID_STORAGE_KEY, minted);
    return minted;
  } catch {
    fallbackDeviceId ??= crypto.randomUUID();
    return fallbackDeviceId;
  }
}

/**
 * The SHA-256 of a user id as lowercase hex, so a person reads as one across
 * the surfaces that send this hash. The id itself never leaves the browser.
 * `undefined` where the browser cannot hash, as on a page not served securely.
 */
async function userHash(userId: string): Promise<string | undefined> {
  try {
    const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(userId));
    return Array.from(new Uint8Array(digest), (byte) => byte.toString(16).padStart(2, "0")).join(
      "",
    );
  } catch {
    return undefined;
  }
}

/**
 * Posts one event to `project`, keyed by the hash of `userId` when someone is
 * signed in and by the browser's id otherwise. Never throws and never waits:
 * a failed delivery is dropped.
 */
export function postToMixpanel(
  project: keyof typeof PROJECT_TOKENS,
  event: string,
  properties: AnalyticsProperties,
  userId?: string,
): void {
  // The time is the event's, not the moment its hash is ready.
  const time = Date.now();
  if (userId === undefined) {
    post(project, event, properties, time, undefined);
    return;
  }
  void userHash(userId).then((user) => post(project, event, properties, time, user));
}

function post(
  project: keyof typeof PROJECT_TOKENS,
  event: string,
  properties: AnalyticsProperties,
  time: number,
  user: string | undefined,
): void {
  try {
    const device = deviceId();
    const payload = {
      event,
      properties: {
        token: PROJECT_TOKENS[project],
        time,
        // With both ids on one event Mixpanel joins the browser to the person.
        distinct_id: user ?? device,
        $device_id: device,
        ...(user ? { $user_id: user } : {}),
        // Mixpanel drops a second event with the same id, so a retried
        // request counts once.
        $insert_id: crypto.randomUUID(),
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
