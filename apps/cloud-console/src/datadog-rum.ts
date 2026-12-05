import { datadogRum, type RumEvent, type RumInitConfiguration } from "@datadog/browser-rum-slim";

/**
 * Datadog RUM for the hosted cloud's console: page loads, route changes,
 * resources, errors, long tasks and actions, so its sessions show next to the
 * server's traces in Datadog, and in Datadog Product Analytics, which reads
 * the same events. Only the cloud's console build carries it (Console ADR
 * 0006); the console the Go server embeds never does.
 *
 * What it does not collect, by design (the cloud's logs are PII-free):
 * - no session replay: the slim SDK has no recorder;
 * - no visitor address: the SDK posts to the cloud's own origin, and the
 *   relay there (`apps/cloud-functions/src/rum-relay.ts`) forwards without it;
 * - no Datadog credential in the page: the relay signs each batch with the
 *   server's key, so the SDK's client token is a placeholder;
 * - no query string or fragment of any URL, where a search, a filter or the
 *   invitation's token could sit ({@link withoutQueries});
 * - no text of what someone clicked: action names are masked;
 * - no id across sign-outs (`trackAnonymousUser: false`) and no user id.
 *
 * Views are named by the matched route (`/console/users/$userId`), not the
 * address, as Vercel's page views are ({@link trackRoute}).
 */

/** The build settings RUM needs; it stays off without an application id. */
export interface RumSettings {
  applicationId: string;
  /** The Datadog site, `datadoghq.eu`. */
  site: string;
  /** `production` or `preview`, Vercel's environment. */
  env: string;
  /** The commit, as the server reports it in `version`. */
  version: string;
}

/** The server's spans carry the first 12 characters of the commit as `version`. */
const VERSION_LENGTH = 12;

/**
 * What the SDK sends as its client token, which it requires: the relay
 * replaces it with the server's key, so no real token is in the bundle.
 */
const RELAY_SIGNS = "signed-by-relay";

/** Where the relay takes the SDK's batches, on the console's own origin. */
export const RUM_PROXY_PATH = "/telemetry/datadog";

let started = false;

/**
 * Starts RUM once, when the build names an application and no script drives
 * the browser (Playwright's end-to-end runs).
 *
 * @returns Whether RUM is on.
 */
export function startDatadogRum(settings: RumSettings): boolean {
  if (started) return true;
  if (!settings.applicationId || navigator.webdriver) return false;
  datadogRum.init(rumConfiguration(settings, window.location.origin));
  started = true;
  return true;
}

/** The address the current view started at, so a re-render starts none. */
let viewPath: string | undefined;

/**
 * Starts a view, named after the route the console shows, whenever the path
 * changes: `/console/users/u1` to `/console/users/u2` is a new view of the same
 * route.
 */
export function trackRoute(route: string | undefined, path: string): void {
  if (!started || !route || path === viewPath) return;
  viewPath = path;
  datadogRum.startView({ name: route });
}

/** The SDK's configuration for `settings`, on a console served from `origin`. */
export function rumConfiguration(settings: RumSettings, origin: string): RumInitConfiguration {
  return {
    applicationId: settings.applicationId,
    clientToken: RELAY_SIGNS,
    site: settings.site as RumInitConfiguration["site"],
    service: "zitadel.console",
    env: settings.env,
    version: settings.version.slice(0, VERSION_LENGTH) || undefined,
    proxy: ({ path, parameters }) => `${origin}${RUM_PROXY_PATH}${path}?${parameters}`,
    // Every session: the console's traffic is small, and retention filters,
    // not the browser, decide what Datadog keeps.
    sessionSampleRate: 100,
    sessionReplaySampleRate: 0,
    trackViewsManually: true,
    trackUserInteractions: true,
    trackResources: true,
    trackLongTasks: true,
    trackAnonymousUser: false,
    enablePrivacyForActionName: true,
    defaultPrivacyLevel: "mask",
    // The console's calls to the server on the same origin start a trace the
    // server's spans join, so a slow screen leads to the span that made it slow.
    // W3C trace context only: the server reads `traceparent`, not Datadog's headers.
    allowedTracingUrls: [
      { match: (url: string) => isServerCall(url, origin), propagatorTypes: ["tracecontext"] },
    ],
    traceSampleRate: 100,
    beforeSend: (event) => {
      withoutQueries(event);
      return true;
    },
  };
}

/** The server's API and OAuth paths on the console's origin. */
function isServerCall(url: string, origin: string): boolean {
  if (!url.startsWith(`${origin}/`)) return false;
  const path = url.slice(origin.length);
  return path.startsWith("/api/") || path.startsWith("/oauth/");
}

/**
 * Drops the query string and the fragment from every URL an event carries:
 * the view's, its referrer, a resource's, an error's resource, and any URL an
 * error's message, stack or causes quote (the API client names the request
 * URL in its errors). The path stays, which holds ids, never values.
 */
export function withoutQueries(event: RumEvent): void {
  const { view } = event;
  view.url = stripped(view.url);
  if (view.referrer) view.referrer = stripped(view.referrer);
  if (event.type === "resource") event.resource.url = stripped(event.resource.url);
  if (event.type === "error") {
    const { error } = event;
    if (error.resource) error.resource.url = stripped(error.resource.url);
    if (error.message) error.message = withoutQueriesIn(error.message);
    if (error.stack) error.stack = withoutQueriesIn(error.stack);
    for (const cause of error.causes ?? []) {
      if (cause.message) cause.message = withoutQueriesIn(cause.message);
      if (cause.stack) cause.stack = withoutQueriesIn(cause.stack);
    }
  }
}

function stripped(url: string): string {
  const end = url.search(/[?#]/);
  return end === -1 ? url : url.slice(0, end);
}

/**
 * A path, absolute or relative, followed by a query string or a fragment, in
 * free text: what follows the `?` or `#` up to the next space or quote goes.
 * Only text after a path is touched, so a sentence's own `?` stays.
 */
const QUOTED_QUERY = /(\/[^\s"'`?#<>]*)[?#][^\s"'`<>)]*/g;

/** `text` with the query string and fragment of every URL it quotes dropped. */
export function withoutQueriesIn(text: string): string {
  return text.replace(QUOTED_QUERY, "$1");
}
