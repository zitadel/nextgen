import { signedInUserId } from "@/auth/session";
import { type ConsoleRuntime, getRuntime } from "@/runtime/runtime";

import { postToMixpanel } from "./mixpanel";

/**
 * Whether this page sends product analytics, and what every event starts
 * with (Console ADR 0008). Where an event goes is `./mixpanel`'s alone: this
 * file and its callers name no vendor.
 */

export type AnalyticsProperties = Readonly<Record<string, string | number | boolean>>;

/** What every console event starts with (docs/product-analytics-events.yaml). */
export type AnalyticsHeader = {
  surface: "console";
  console_version?: string;
  server_kind: string;
};

export type AnalyticsTarget = {
  header: AnalyticsHeader;
  /** Whether the events count as customer traffic, as the CLI's `environment` says of a run. */
  environment: "production" | "development";
};

export type AnalyticsEnvironment = {
  /** What the server's runtime document says; absent means its operator has analytics off. */
  analytics: ConsoleRuntime["analytics"];
  /** Vite's mode: `test` under Vitest. */
  mode: string;
  /** Whether this is a production build, as opposed to the dev server. */
  production: boolean;
  /** Whether a script drives the browser, as Playwright does. */
  automated: boolean;
};

/**
 * The header of a page's events and the environment they count as, or
 * `undefined` when it sends nothing: the server's operator turned analytics
 * off (`console.analytics.enabled`) or the server predates the switch, a test
 * runs, or a script drives the browser. Events count as production only from
 * a production build of the console on a deployment the server calls
 * production, so our own development never reaches customer data.
 */
export function resolveAnalyticsTarget(env: AnalyticsEnvironment): AnalyticsTarget | undefined {
  if (!env.analytics || env.mode === "test" || env.automated) return undefined;
  const { server_kind, server_version, environment } = env.analytics;
  const released = env.production && environment === "production";
  return {
    environment: released ? "production" : "development",
    header: {
      surface: "console",
      ...(server_version ? { console_version: server_version } : {}),
      server_kind,
    },
  };
}

function currentTarget(): AnalyticsTarget | undefined {
  return resolveAnalyticsTarget({
    analytics: getRuntime().analytics,
    mode: import.meta.env.MODE,
    production: import.meta.env.PROD,
    automated: navigator.webdriver === true,
  });
}

/**
 * Sends `event` with the console's header, or does nothing when this page
 * sends no analytics. Never throws and never waits: a failed delivery is
 * dropped, so analytics cannot change what the console does.
 *
 * `userId` is the person signed in, if anyone is. Only a hash of it leaves the
 * browser, the one the CLI sends for the same person, so a journey can be
 * followed from one to the other.
 */
export function sendEvent(
  event: string,
  properties: AnalyticsProperties,
  target: AnalyticsTarget | undefined = currentTarget(),
  userId: string | undefined = signedInUserId(),
): void {
  if (!target) return;
  postToMixpanel(
    target.environment,
    event,
    { ...target.header, environment: target.environment, ...properties },
    userId,
  );
}
