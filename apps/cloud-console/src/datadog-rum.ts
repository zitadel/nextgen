import { datadogRum, type RumEvent, type RumInitConfiguration } from "@datadog/browser-rum-slim";

import { INVITATION_PAGE } from "./invitation-page";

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
 * - nothing from the invitation page, whose link carries a token: every
 *   event of its view is dropped (root ADR 086 §10);
 * - no query string or fragment of any URL, where a search, a filter or the
 *   invitation's token could sit ({@link withoutQueries});
 * - no generated resource id, and no variable name a customer chose, in any
 *   URL or error text, so a page is `/console/users/user_*`, not one end
 *   user's ({@link withoutIds});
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

/** The route and address the current view started at, so a re-render starts none. */
let viewKey: string | undefined;

/**
 * Starts a view, named after the route the console shows, whenever the route
 * or the path changes: `/console/users/u1` to `/console/users/u2` is a new
 * view of the same route. The console takes both from the router's committed
 * matches, so a route never pairs with another navigation's path.
 */
export function trackRoute(route: string | undefined, path: string): void {
  const key = `${route} ${path}`;
  if (!started || !route || key === viewKey) return;
  viewKey = key;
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
    // The SDK sends only the fields it lets `beforeSend` change; an error
    // whose causes quote a query or an id, which it would send unchanged, is
    // dropped and reported again without its causes.
    beforeSend: (event) => {
      if (INVITATION_PAGE.test(stripped(event.view.url))) return false;
      if (causesQuoteQueries(event)) {
        const again = withoutCauses(event);
        queueMicrotask(() => datadogRum.addError(again, { causes_dropped: true }));
        return false;
      }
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
 * the view's, its referrer, a resource's, an error's resource, a long task's
 * scripts, and any URL an error's message or stack quotes (the API client
 * names the request URL in its errors). The path stays, its generated ids
 * and variable names masked ({@link withoutIds}).
 */
export function withoutQueries(event: RumEvent): void {
  const { view } = event;
  view.url = stripped(view.url);
  if (view.referrer) view.referrer = stripped(view.referrer);
  const lcp = event.type === "view" ? event.view.performance?.lcp : undefined;
  if (lcp?.resource_url) lcp.resource_url = stripped(lcp.resource_url);
  if (event.type === "resource") event.resource.url = stripped(event.resource.url);
  if (event.type === "error") {
    const { error } = event;
    if (error.resource) error.resource.url = stripped(error.resource.url);
    if (error.message) error.message = withoutQueriesIn(error.message);
    if (error.stack) error.stack = withoutQueriesIn(error.stack);
    if (error.handling_stack) error.handling_stack = withoutQueriesIn(error.handling_stack);
  }
  if (event.type === "long_task") {
    for (const script of event.long_task.scripts ?? []) {
      if (script.source_url) script.source_url = stripped(script.source_url);
      if (script.invoker) script.invoker = withoutQueriesIn(script.invoker);
    }
  }
}

/**
 * The error of `event`, without the causes the SDK would send unchanged:
 * its own message and stack, with queries and ids dropped, so a chained
 * failure still shows up in Datadog.
 */
export function withoutCauses(event: RumEvent): Error {
  const message = event.type === "error" ? event.error.message : "";
  const again = new Error(withoutQueriesIn(message));
  const stack = event.type === "error" ? event.error.stack : undefined;
  again.stack = stack ? withoutQueriesIn(stack) : undefined;
  return again;
}

/**
 * Whether an error's causes quote a URL with a query or a fragment, or a
 * generated id: the SDK
 * sends causes as it collected them, whatever `beforeSend` changes.
 */
export function causesQuoteQueries(event: RumEvent): boolean {
  if (event.type !== "error") return false;
  return (event.error.causes ?? []).some((cause) =>
    [cause.message, cause.stack].some((text) => text && withoutQueriesIn(text) !== text),
  );
}

function stripped(url: string): string {
  const end = url.search(/[?#]/);
  return withoutIds(end === -1 ? url : url.slice(0, end));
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
 * `text` with the query string and fragment of every URL it quotes dropped.
 * A query runs to the next space or quote. Closing parentheses at its end
 * that its own opening ones don't match belong to the text around the URL,
 * as in a stack frame `at f (https://host/app.js?v=1:2:3)`, and are kept.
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
