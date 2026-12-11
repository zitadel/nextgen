import {
  type BrowserOptions,
  browserTracingIntegration,
  type Event,
  init,
  replayIntegration,
} from "@sentry/browser";
// Replay's compression worker as a file of the build, served from the
// console's own origin: the SDK's default builds it from a `blob:` URL, which
// the console's `script-src 'self'` refuses (vite.ts drops that default).
import replayWorkerUrl from "@sentry/replay/worker-bundler?worker&url";

import { INVITATION_PAGE } from "./invitation-page";

/**
 * Sentry for the hosted cloud's console: errors, page load and navigation
 * traces that continue into the server's own (its OTLP spans land in the same
 * Sentry organization), and session replays. Only the cloud's console build
 * carries it (Console ADR 0006); the console the Go server embeds never does.
 *
 * What it does not collect, by design (the cloud's telemetry is PII-free):
 * - no visitor address: the SDK posts to the cloud's own origin (`tunnel`),
 *   and the relay there (`apps/cloud-functions/src/sentry-relay.ts`) forwards
 *   without it;
 * - no user (and so no inferred address), no cookie, no header, no body, no
 *   query string (`dataCollection`);
 * - nothing from the invitation page, whose link carries a token: its events
 *   are dropped (root ADR 086 §10);
 * - no query string or fragment of any URL, and no generated resource id or
 *   variable name a customer chose, in any event, span or replay breadcrumb
 *   ({@link withoutQueriesIn}), so a page is `/console/users/user_*`, not one
 *   end user's;
 * - no text a replay shows and nothing typed: replays mask all text and
 *   inputs and block media, and record no network detail and no console.
 */

/** The build settings Sentry needs; it stays off without a DSN. */
export interface SentrySettings {
  /** The console's Sentry project, `CONSOLE_SENTRY_DSN`. */
  dsn: string;
  /** `production` or `preview`, Vercel's environment. */
  env: string;
  /** The commit, as the server reports it in `version`. */
  version: string;
}

/** The server's spans carry the first 12 characters of the commit as `version`. */
const VERSION_LENGTH = 12;

/** Where the relay takes the SDK's envelopes, on the console's own origin. */
export const SENTRY_TUNNEL = "/telemetry/sentry";

/**
 * The share of sessions recorded from the start. The plan includes 10,000
 * replays a month; a session with an error is always kept
 * ({@link REPLAYS_ON_ERROR}).
 */
export const REPLAYS_PER_SESSION = 0.05;
const REPLAYS_ON_ERROR = 1;

let started = false;

/**
 * Starts Sentry once, when the build names a project and no script drives
 * the browser (Playwright's end-to-end runs).
 *
 * @returns Whether Sentry is on.
 */
export function startSentry(settings: SentrySettings): boolean {
  if (started) return true;
  if (!settings.dsn || navigator.webdriver) return false;
  init(sentryOptions(settings));
  started = true;
  return true;
}

/** The routes the console showed, by path, newest last; bounded. */
const routes = new Map<string, string>();
const MAX_ROUTES = 50;

/**
 * Records the route the console matched for a path, so Sentry names page
 * loads and navigations by it (`/console/users/$userId`), as Vercel's page
 * views are named. The console takes both from the router's committed
 * matches, so a route never pairs with another navigation's path.
 */
export function trackRoute(route: string | undefined, path: string): void {
  if (!route) return;
  routes.delete(path);
  routes.set(path, route);
  if (routes.size > MAX_ROUTES) routes.delete(routes.keys().next().value as string);
}

/** The route a path showed, or the path with its ids masked. */
export function routeOf(pathname: string): string {
  return routes.get(pathname) ?? withoutIds(pathname);
}

/** The SDK's configuration for `settings`. */
export function sentryOptions(settings: SentrySettings): BrowserOptions {
  return {
    dsn: settings.dsn,
    environment: settings.env,
    release: settings.version.slice(0, VERSION_LENGTH) || undefined,
    tunnel: SENTRY_TUNNEL,
    // SDK 11 has no sendDefaultPii: this is what decides what it collects.
    dataCollection: {
      userInfo: false,
      cookies: false,
      httpHeaders: false,
      httpBodies: [],
      urlQueryParams: false,
    },
    routeProvider: {
      resolveRoute: (url) => routeOf(url.pathname),
      resolveCurrentRoute: () => routeOf(window.location.pathname),
    },
    integrations: [
      browserTracingIntegration(),
      replayIntegration({
        maskAllText: true,
        maskAllInputs: true,
        blockAllMedia: true,
        networkDetailAllowUrls: [],
        workerUrl: replayWorkerUrl,
        beforeAddRecordingEvent: (event) => withoutReplayDetail(event),
      }),
    ],
    // Every page load and navigation: the console's traffic is small
    // against the plan's 10M performance units.
    tracesSampleRate: 1,
    // The server's API and OAuth paths on the console's origin get
    // `traceparent`, which the server continues behind Vercel's edge (ADR
    // 080), so a console navigation and the server spans it caused are one
    // trace. Nothing cross-origin gets it.
    tracePropagationTargets: [/^\/(?:api|oauth)\//],
    propagateTraceparent: true,
    replaysSessionSampleRate: REPLAYS_PER_SESSION,
    replaysOnErrorSampleRate: REPLAYS_ON_ERROR,
    beforeBreadcrumb: (breadcrumb) =>
      breadcrumb.category === "console" ? null : scrubbed(breadcrumb),
    beforeSend: (event) => (onInvitationPage(event) ? null : scrubbed(event)),
    beforeSendSpan: (span) => {
      span.name = withoutQueriesIn(span.name);
      span.attributes = scrubbed(span.attributes);
      return span;
    },
  };
}

/** Whether the event happened on the invitation page. */
function onInvitationPage(event: Event): boolean {
  return [event.request?.url, window.location.href].some(
    (url) => url !== undefined && INVITATION_PAGE.test(url),
  );
}

/** A replay's recording event as `beforeAddRecordingEvent` gets it. */
type RecordingEvent = { type: number; data: unknown };

/** rrweb's custom event, which carries the replay's breadcrumbs and spans. */
const CUSTOM_EVENT = 5;

/**
 * A replay's recording event without what the rest of Sentry does not get:
 * console breadcrumbs dropped, and the queries and ids of every URL its
 * breadcrumbs and resource spans name masked. The DOM itself is masked by the
 * integration's options.
 */
export function withoutReplayDetail<T extends RecordingEvent>(event: T): T | null {
  if (event.type !== CUSTOM_EVENT) return event;
  const data = event.data as { tag?: string; payload?: { category?: string } } | undefined;
  if (data?.tag === "breadcrumb" && data.payload?.category === "console") return null;
  return scrubbed(event);
}

/**
 * `value` with every string in it passed through {@link withoutQueriesIn},
 * in place for objects and arrays, and HTTP query and fragment attributes
 * removed.
 */
export function scrubbed<T>(value: T): T {
  return scrub(value, 0) as T;
}

/** Deeper than any event the SDK builds; a cycle stops here. */
const MAX_DEPTH = 12;

/** Span attributes that hold a URL's query string or fragment on their own. */
const QUERY_KEYS = new Set(["http.query", "http.fragment", "url.query", "url.fragment"]);

function scrub(value: unknown, depth: number): unknown {
  if (typeof value === "string") return withoutQueriesIn(value);
  if (depth >= MAX_DEPTH || value === null || typeof value !== "object") return value;
  if (Array.isArray(value)) {
    for (let i = 0; i < value.length; i++) value[i] = scrub(value[i], depth + 1);
    return value;
  }
  const record = value as Record<string, unknown>;
  for (const key of Object.keys(record)) {
    if (QUERY_KEYS.has(key)) {
      delete record[key];
      continue;
    }
    record[key] = scrub(record[key], depth + 1);
  }
  return record;
}

/**
 * A generated resource id, `user_01JD…` (ULID) or `proj_0f9c…` (UUID), or a
 * bare UUID. Named ids such as `proj_platform` name no end user and stay.
 */
const RESOURCE_ID =
  /\b([a-z][a-z_]*_)?(?:[0-9A-HJKMNP-TV-Z]{26}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})\b/g;

/**
 * A variable's name in an API path, `/variables/SMTP_PASSWORD`: the one path
 * segment the customer names rather than the server generates.
 */
const VARIABLE_NAME = /(\/variables\/)[^/\s"'`?#<>()]+/g;

/**
 * `text` with every generated resource id replaced by its prefix and `*`,
 * and every variable name in a path by `*`.
 */
export function withoutIds(text: string): string {
  return text
    .replace(RESOURCE_ID, (_match, prefix?: string) => `${prefix ?? ""}*`)
    .replace(VARIABLE_NAME, "$1*");
}

/**
 * A path followed by a query string or a fragment, in free text. Only text
 * after a path is touched, so a sentence's own `?` stays.
 */
const QUOTED_QUERY = /(\/[^\s"'`?#<>]*)([?#][^\s"'`<>]*)/g;

/**
 * `text` with its ids masked ({@link withoutIds}) and the query string and
 * fragment of every URL it quotes dropped. A query runs to the next space or
 * quote. Closing parentheses at its end that its own opening ones don't match
 * belong to the text around the URL, as in a stack frame
 * `at f (https://host/app.js?v=1:2:3)`, and are kept.
 */
export function withoutQueriesIn(text: string): string {
  return withoutIds(text).replace(QUOTED_QUERY, (_match, path: string, query: string) => {
    let unmatched = 0;
    for (const char of query) {
      if (char === "(") unmatched--;
      else if (char === ")") unmatched++;
    }
    let kept = "";
    for (let i = query.length - 1; unmatched > 0 && query[i] === ")"; i--) {
      kept += ")";
      unmatched--;
    }
    return path + kept;
  });
}
