import { signedInUserId } from "@/auth/session";
import { type ConsoleRuntime, getRuntime } from "@/runtime/runtime";

import { postToMixpanel } from "./mixpanel";

export type AnalyticsProperties = Readonly<Record<string, string | number | boolean>>;

/**
 * What every event of this page starts with (docs/product-analytics-events.yaml),
 * without the header's `console_version`: the server's version stays out of
 * the document anyone can read (Console ADR 0008),
 * or `undefined` when the page sends nothing: the server's operator turned
 * analytics off (`console.analytics.enabled`) or the server predates the
 * switch, a test runs, or a script drives the browser. `environment` is
 * `production` only for a production build of the console on a deployment the
 * server calls production, so our own development never reaches customer data.
 */
export function analyticsHeader(page: {
  /** What the server's runtime document says; absent means analytics is off. */
  analytics: ConsoleRuntime["analytics"];
  /** Vite's mode: `test` under Vitest. */
  mode: string;
  /** Whether this is a production build, as opposed to the dev server. */
  production: boolean;
  /** Whether a script drives the browser, as Playwright does. */
  automated: boolean;
}) {
  if (!page.analytics || page.mode === "test" || page.automated) return undefined;
  const { server_kind, environment } = page.analytics;
  const released = page.production && environment === "production";
  return {
    surface: "console",
    server_kind,
    environment: released ? "production" : "development",
  } as const;
}

/**
 * The SHA-256 of a user id as lowercase hex: `user_hash`, the value the CLI
 * sends for the same person (ADR 096). The id itself never leaves the browser.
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
 * Sends `event` with the console's header and, while someone is signed in,
 * their `user_hash`, or does nothing when this page sends no analytics
 * (Console ADR 0008). Never throws and never waits: a failed delivery is
 * dropped, so analytics cannot change what the console does.
 */
export function sendEvent(event: string, properties: AnalyticsProperties): void {
  const header = analyticsHeader({
    analytics: getRuntime().analytics,
    mode: import.meta.env.MODE,
    production: import.meta.env.PROD,
    automated: navigator.webdriver === true,
  });
  if (!header) return;
  const userId = signedInUserId();
  if (!userId) {
    postToMixpanel(header.environment, event, { ...header, ...properties });
    return;
  }
  void userHash(userId).then((user_hash) =>
    postToMixpanel(header.environment, event, {
      ...header,
      ...properties,
      ...(user_hash ? { user_hash } : {}),
    }),
  );
}
