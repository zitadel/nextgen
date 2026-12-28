import type { APIContext } from "astro";
import type {
  ZitadelAuthResult,
  ZitadelAuthState,
  ZitadelEnsureAuthenticatedOptions,
  ZitadelEnsureUnauthenticatedOptions,
  ZitadelMiddlewareOptions,
  ZitadelProxyRoute,
  ZitadelResolveSessionOptions,
  ZitadelServerConnection,
} from "@zitadel/sdk-core/middleware";
import { joinURL } from "ufo";

import {
  assertLoginPath,
  assertSignInOptions,
  ZitadelRuntimeError,
  decideEnsureAuthenticated,
  decideEnsureUnauthenticated,
  ENSURE_UNAVAILABLE_STATUS,
  ENSURE_UNAVAILABLE_TEXT,
  HOP_BY_HOP,
  INTERNAL_HEADERS,
  filterResponseHeaders,
  loginRedirectUrl,
  matchesProtectedRoutes,
  matchesRoutes,
  proxyRoute,
  proxySessionCookies,
  refusedProxyResponse,
  SESSION_COOKIE_CACHE_CONTROL,
  requiresProjectSecret,
  resolveSession,
  serializeSessionCookie,
} from "@zitadel/sdk-core/middleware";
import type { ZitadelLoginPageOptions } from "@zitadel/sdk-core/session";

/**
 * The process environment, or an empty record where there is no `process`.
 *
 * Some edge and serverless runtimes define no `process`. Reading the environment defensively
 * means that leaving out `url` or `projectSecret` falls back to the default instead of throwing
 * a `ReferenceError`.
 */
const PROCESS_ENV: Record<string, string | undefined> =
  typeof process !== "undefined" && process.env ? process.env : {};

/**
 * The type of the Astro middleware that {@link createZitadelMiddleware} returns.
 *
 * The type is declared structurally from `APIContext` instead of importing `MiddlewareHandler`, so
 * a change in how Astro types its middleware does not change this package's declarations. The
 * shape is assignable to Astro's `MiddlewareHandler`, because it accepts a `next` function that
 * takes no argument and the middleware never passes one.
 *
 * Use it to type a middleware that you compose with {@link createZitadelMiddleware} through
 * `sequence()` from `astro:middleware`. The middleware returns a `Promise` of a `Response` and
 * always receives the request event and the downstream `next` function.
 *
 * @example
 * ```ts
 * import type { ZitadelMiddleware } from "@zitadel/sdk-astro/server";
 *
 * export const logRequests: ZitadelMiddleware = async (event, next) => {
 *   console.log(event.request.method, event.url.pathname);
 *   return next();
 * };
 * ```
 */
export type ZitadelMiddleware = (
  event: APIContext,
  next: () => Promise<Response>,
) => Promise<Response>;

declare global {
  // eslint-disable-next-line @typescript-eslint/no-namespace
  namespace App {
    /**
     * The shape of `event.locals`, which Astro reads to type the request locals.
     *
     * Declaring the interface here merges {@link Locals.zitadelAuth} into your own `App.Locals`
     * from `src/env.d.ts`, so {@link getAuth} and pages see the typed auth result without any
     * manual wiring.
     */
    interface Locals {
      /**
       * The verified auth result of the current request.
       *
       * The middleware from {@link createZitadelMiddleware} writes it on every request that is
       * neither proxied nor ignored. It is `undefined` before the middleware has run and on routes listed in
       * {@link ZitadelMiddlewareOptions.ignoredRoutes}. Read it through {@link getAuth}, which
       * turns the missing case into a signed-out result.
       */
      zitadelAuth?: ZitadelAuthResult;
      /**
       * Whether the backend gave no verdict on the session of the current request.
       *
       * The middleware writes it beside {@link Locals.zitadelAuth}. {@link ensureAuthenticated} reads it so
       * it never sends a visitor who may be signed in to the login page.
       */
      zitadelUndecided?: boolean;
      /**
       * The login page the middleware of the current request redirects a signed-out visitor to.
       *
       * The middleware writes it beside {@link Locals.zitadelAuth}, from its
       * {@link ZitadelMiddlewareOptions.loginPath}. {@link ensureAuthenticated} reads it as the default of
       * its own `loginPath`, so a page sends the visitor to the same sign-in page as the middleware does.
       * It is `undefined` where {@link Locals.zitadelAuth} is.
       */
      zitadelLoginPath?: string;
      /**
       * The backend and the project the middleware judged the session of the current request by.
       *
       * The middleware writes it beside {@link Locals.zitadelAuth}, so `getMe` reads the signed-in
       * user's data from the same backend for the same project. It is `undefined` where
       * {@link Locals.zitadelAuth} is, and `getMe` then answers `null`.
       */
      zitadelConnection?: ZitadelServerConnection;
    }
  }
}

/**
 * Builds the request headers that the proxy sends to the auth backend.
 *
 * The function copies every incoming header except the hop-by-hop and SDK-internal ones, then
 * sets the `x-forwarded-*` headers so the backend can see the real client origin. A
 * `x-forwarded-for` chain that a CDN or load balancer already set is kept, and the direct client
 * address from `event.clientAddress` is appended to it, so the backend sees the full proxy
 * path. When no chain exists, the chain starts with that address. When the platform adapter
 * cannot resolve a client address, the chain is left as received and the proxy does not fail.
 * `x-forwarded-host` and `x-forwarded-proto` are set only when absent, which preserves the values
 * that an upstream CDN injected.
 *
 * @param event - The current Astro request event.
 * @returns A `Headers` instance that is safe to forward to the backend.
 */
function buildUpstreamHeaders(event: APIContext): Headers {
  const headers = new Headers();
  for (const [key, value] of event.request.headers) {
    const lower = key.toLowerCase();
    if (HOP_BY_HOP.has(lower) || INTERNAL_HEADERS.has(lower)) {
      continue;
    }
    headers.set(key, value);
  }

  // Always append the direct client IP to the X-Forwarded-For chain so the
  // upstream auth server sees the full proxy path. We never skip this even when
  // a chain is already present — a load balancer may have set XFF before the
  // request reached this server, and our hop must still be recorded.
  let clientIp: string | undefined;
  try {
    clientIp = event.clientAddress;
  } catch {
    // clientAddress throws when the adapter cannot resolve a client address;
    // treat that as "no IP" rather than failing the proxy.
    clientIp = undefined;
  }
  if (clientIp) {
    const existingXff = headers.get("x-forwarded-for");
    headers.set("x-forwarded-for", existingXff ? `${existingXff}, ${clientIp}` : clientIp);
  }

  if (!headers.has("x-forwarded-host")) {
    headers.set("x-forwarded-host", event.url.host);
  }

  if (!headers.has("x-forwarded-proto")) {
    headers.set("x-forwarded-proto", event.url.protocol.replace(":", ""));
  }

  return headers;
}

/**
 * Forwards a request under the proxy path to the auth backend and returns the backend response.
 *
 * The proxy exists so the browser only ever talks to the app's own origin. The response keeps its
 * `set-cookie` headers. Hop-by-hop headers are stripped in both directions, a `location` header
 * is kept only as a redirect onto this app, and the session cookie travels under this project's
 * own name in the browser and under the server's name upstream. The request body is read into a
 * buffer first, because a streaming body would need the `duplex` option, which platform adapters
 * do not support uniformly. The redirect mode is `manual`, so a backend redirect reaches the
 * browser instead of being followed on the server. The project secret is attached as the bearer
 * on the `POST /sessions/exchange` handoff alone, because on every operation it would turn this
 * public boundary into an open relay with project authority. A credential that the caller
 * supplied is preserved. A response that sets a session cookie is marked as not cacheable by a
 * shared cache.
 *
 * @param event - The current Astro request event.
 * @param authUrl - The base URL of the auth backend.
 * @param route - Where the request goes ({@link proxyRoute}).
 * @param projectId - The project id this app signs its users in to.
 * @param projectSecret - The project secret, or `undefined` when none is configured.
 * @param proxyTimeoutMs - The time in milliseconds after which the backend request is aborted.
 * @returns The proxied backend `Response`.
 * @throws Error when the backend does not answer within `proxyTimeoutMs` or cannot be reached.
 */
async function proxyRequest(
  event: APIContext,
  authUrl: string,
  route: ZitadelProxyRoute,
  projectId: string | undefined,
  projectSecret: string | undefined,
  proxyTimeoutMs: number,
): Promise<Response> {
  const { url } = event;
  const suffix = route.path;
  const target = `${joinURL(authUrl, suffix)}${url.search}`;

  const method = event.request.method;
  const hasBody = !["GET", "HEAD"].includes(method);
  // Read the body eagerly so the upstream fetch receives a concrete buffer
  // rather than a streaming body (which would require the `duplex` option and
  // is not supported uniformly across platform adapters).
  const buffered = hasBody ? await event.request.arrayBuffer() : undefined;
  const body = buffered && buffered.byteLength > 0 ? buffered : undefined;

  const upstreamHeaders = buildUpstreamHeaders(event);
  for (const [name, value] of Object.entries(route.headers)) {
    upstreamHeaders.set(name, value);
  }
  const sessionCookies = proxySessionCookies(
    {
      method,
      path: suffix,
      search: url.search,
      cookie: event.request.headers.get("cookie"),
      requestUrl: url,
      forwardedProto: event.request.headers.get("x-forwarded-proto"),
      forwardedHost: event.request.headers.get("x-forwarded-host"),
    },
    projectId,
    { url: authUrl, timeoutMs: proxyTimeoutMs },
  );
  if (sessionCookies.upstreamCookie === null) {
    upstreamHeaders.delete("cookie");
  } else {
    upstreamHeaders.set("cookie", sessionCookies.upstreamCookie);
  }

  // ADR 036: attach the project secret only to the handoff exchange — on every
  // operation it would make this public boundary an open relay with project
  // authority. A caller-supplied credential is preserved.
  if (
    requiresProjectSecret(method, suffix, upstreamHeaders) &&
    !upstreamHeaders.has("authorization") &&
    projectSecret
  ) {
    upstreamHeaders.set("authorization", `Bearer ${projectSecret}`);
  }

  const upstream = await fetch(target, {
    method,
    headers: upstreamHeaders,
    body,
    redirect: "manual",
    signal: AbortSignal.timeout(proxyTimeoutMs),
  });

  // The app's own request URL: the origin a proxied redirect may name, and the
  // base a relative one resolves against (the IdP callback's 303 needs it).
  const responseHeaders = filterResponseHeaders(upstream.headers, url.toString());

  const answer = await sessionCookies.toBrowser(upstream);
  for (const cookie of answer.setCookies) {
    responseHeaders.append("set-cookie", cookie);
  }
  if (answer.setCookies.length > 0) {
    responseHeaders.set("cache-control", SESSION_COOKIE_CACHE_CONTROL);
  }

  return new Response(answer.body, {
    status: upstream.status,
    headers: responseHeaders,
  });
}

/**
 * The options that {@link createZitadelMiddleware} passes to the auth step.
 *
 * They are the route policy plus what the shared session resolver judges the session by, taken
 * from the public {@link ZitadelMiddlewareOptions} after defaults are applied.
 */
interface AuthHandlerOptions extends ZitadelResolveSessionOptions {
  /**
   * The route patterns that require a session.
   */
  readonly protectedRoutes: readonly string[];
  /**
   * The relative path that a signed-out visitor to a protected route is redirected to.
   */
  readonly loginPath: string;
  /**
   * The sign-in options that the redirect to the login page carries.
   */
  readonly signInOptions?: ZitadelLoginPageOptions;
}

/**
 * Verifies the session, records the result, and either continues the request or redirects.
 *
 * The function writes the auth result to `event.locals.zitadelAuth`, and the backend and
 * project it judged the session by to `event.locals.zitadelConnection`, then continues the
 * request through `next`, or redirects to the login page with status `302` on a protected route
 * that has no valid session. Either way the response carries the session cookies that the verdict
 * asks for. When the backend cannot say whether the session is live, a protected route answers
 * `503` instead of redirecting, because the user may well be signed in.
 *
 * A cookie of a dead session is cleared so the browser stops replaying it, and a session of this
 * project that is still under the shared cookie name is copied to the project's own cookie. A
 * live session that signs no one in here, such as an anonymous one whose sign-in may still
 * complete or one of another project, keeps its cookie, and so does a session the backend gave no
 * verdict on. The cookies are written as `set-cookie` headers on the response, with every
 * attribute given in full, because the response of a page may be built after the middleware
 * returns. Responses that set a session cookie are marked as not cacheable by a shared cache.
 *
 * @param event - The current Astro request event.
 * @param next - The downstream function from the middleware.
 * @param opts - The route policy and the session verification options.
 * @returns The response to send.
 */
async function handleAuth(
  event: APIContext,
  next: () => Promise<Response>,
  opts: AuthHandlerOptions,
): Promise<Response> {
  const { protectedRoutes, loginPath, signInOptions, ...verification } = opts;
  const { pathname } = event.url;

  const authHeader = event.request.headers.get("authorization");
  const bearerToken = authHeader?.startsWith("Bearer ") ? authHeader.slice(7) : null;
  const {
    auth,
    undecided,
    cookies: sessionCookies,
  } = await resolveSession(
    {
      bearer: bearerToken,
      cookie: (name) => event.cookies.get(name)?.value,
      requestUrl: event.url,
      forwardedProto: event.request.headers.get("x-forwarded-proto"),
      forwardedHost: event.request.headers.get("x-forwarded-host"),
    },
    verification,
  );

  event.locals.zitadelAuth = auth;
  event.locals.zitadelUndecided = undecided;
  event.locals.zitadelConnection = { url: verification.url, projectId: verification.projectId };
  event.locals.zitadelLoginPath = loginPath;
  const setCookies = sessionCookies.map(serializeSessionCookie);

  // The backend could not say whether the session is live. The user may well
  // be signed in, so a protected route answers 503 rather than send them to
  // the login page.
  if (undecided && matchesProtectedRoutes(pathname, protectedRoutes)) {
    return new Response("Service Unavailable", { status: 503 });
  }

  // A dead session's cookie is cleared so the browser stops replaying it, and a
  // session of this project still under the shared name is copied to the
  // project's own cookie. A live session that signs no one in here (an
  // anonymous one, whose sign-in may still complete, or one of another project)
  // keeps its cookie, and so does one the backend gave no verdict on.
  if (!auth.isAuthenticated && matchesProtectedRoutes(pathname, protectedRoutes)) {
    const headers = new Headers({
      location: loginRedirectUrl(loginPath, event.url, signInOptions).toString(),
    });
    for (const cookie of setCookies) {
      headers.append("set-cookie", cookie);
    }
    if (setCookies.length > 0) {
      headers.set("cache-control", SESSION_COOKIE_CACHE_CONTROL);
    }
    return new Response(null, { status: 302, headers });
  }

  const response = await next();
  if (setCookies.length === 0) {
    return response;
  }
  // The headers of a response that a page built may be immutable, so the
  // cookies go onto a copy that is always safe to change.
  const answer = new Response(response.body, response);
  for (const cookie of setCookies) {
    answer.headers.append("set-cookie", cookie);
  }
  answer.headers.set("cache-control", SESSION_COOKIE_CACHE_CONTROL);
  return answer;
}

/**
 * Creates the Astro middleware that proxies the auth backend, verifies sessions and protects
 * routes.
 *
 * The middleware is the server half of Zitadel sign-in. It exists so the browser only ever talks
 * to your own origin, so the project secret never leaves the server, and so every page request
 * knows whether the visitor is signed in. Create it once per app in `src/middleware.ts`, export
 * it as `onRequest`, and compose it with your own middleware through `sequence()` from
 * `astro:middleware`. Pages that Astro renders ahead of time at build do not run it, because
 * they have no request to judge, so a page in `protectedRoutes` must render on demand: the
 * middleware throws for a prerendered one, which fails the build.
 *
 * For each request the middleware, in order:
 *
 * 1. passes a prerendered page straight to `next`, because the page has no request headers or
 *    cookies at build time, and throws if the page matches `protectedRoutes`;
 * 2. answers `400` to any request that carries `x-zitadel-auth-token`. The header is an internal
 *    channel that only the SDK writes after verifying a session, so a client has no reason to send
 *    it, and refusing it outright is safer than removing it, because no framework's header
 *    mutability matters then. The check covers every route, including ignored routes and the
 *    proxy path;
 * 3. passes requests that match {@link ZitadelMiddlewareOptions.ignoredRoutes} straight to
 *    `next`, without proxying, verification or `event.locals.zitadelAuth`;
 * 4. proxies requests under {@link ZitadelMiddlewareOptions.proxyPath} to
 *    {@link ZitadelMiddlewareOptions.url}, so the browser talks to the auth backend same-origin.
 *    The project secret is attached as the bearer on the `POST /sessions/exchange` handoff alone
 *    and never reaches the browser;
 * 5. verifies the session token against the server's JWKS with Web Crypto, or asks the backend
 *    about an opaque token, and stores the result in `event.locals.zitadelAuth`. On a protected
 *    route with no session it redirects to {@link ZitadelMiddlewareOptions.loginPath} with the
 *    requested path in `?next=`, so the user returns there after signing in. When the backend
 *    cannot say whether the session is live, a protected route answers `503` instead of sending a
 *    possibly signed-in user to the login page.
 *
 * A session counts only in the app's own project, so a session of another project on the same
 * host does not sign anyone in.
 *
 * Settings that are left out fall back to the environment. Astro fills `import.meta.env` from
 * `.env` files and not `process.env`, so read the values from `astro:env/server` or
 * `import.meta.env` and pass them in, as in the example. An empty value counts as unset. The
 * fallbacks are `ZITADEL_URL` for `url` (then `http://localhost:8080`), `ZITADEL_PROJECT_SECRET`
 * for `projectSecret`, and `ZITADEL_PROJECT_ID` and then `PUBLIC_ZITADEL_PROJECT_ID` for
 * `projectId`. Without a `projectSecret` the session handoff cannot be exchanged. The values are
 * read once, when the middleware is created, so they do not change afterwards.
 *
 * The middleware uses only Web APIs, which are `fetch`, Web Crypto and `AbortSignal.timeout`, and
 * reads `process.env` only when `process` exists. It therefore runs on Cloudflare Workers and
 * other edge adapters.
 *
 * Naming: Astro calls this layer middleware: it is the onRequest export of src/middleware.ts and
 * is composed with sequence(), so the name ends in Middleware and the call reads export const
 * onRequest = createZitadelMiddleware(...). It is a factory, called once to return the
 * middleware, so it starts with create.
 *
 * A signed-out request for a protected route is redirected with an absolute URL on the origin of
 * the request, such as `https://app.example.com/login?next=%2Fadmin`.
 *
 * The proxy forwards a client's `x-forwarded-host` and `x-forwarded-proto` unchanged and sets them
 * from the request only when the client sent none. It cannot tell a trusted CDN or load balancer
 * from a client, and the server builds the OAuth issuer and the `Secure` decision for session
 * cookies from those headers, so strip them at the edge when clients can reach the app directly.
 *
 * @param options - The middleware settings, which are all optional. `projectSecret` is the
 *   project service key, sent as the bearer on the `POST /sessions/exchange` handoff only.
 * @returns An Astro middleware of type {@link ZitadelMiddleware}.
 * @throws Error when `loginPath` is not a relative path that starts with a single `/`, because an
 *   absolute or protocol-relative URL would let the login redirect leave the app, which is an
 *   open redirect.
 * @example
 * ```ts
 * import { ZITADEL_PROJECT_ID, ZITADEL_PROJECT_SECRET, ZITADEL_URL } from "astro:env/server";
 * import { createZitadelMiddleware } from "@zitadel/sdk-astro/server";
 *
 * export const onRequest = createZitadelMiddleware({
 *   url: ZITADEL_URL,
 *   projectSecret: ZITADEL_PROJECT_SECRET,
 *   projectId: ZITADEL_PROJECT_ID,
 *   protectedRoutes: ["/admin*", "/dashboard*"],
 *   loginPath: "/login",
 * });
 * ```
 * @example
 * ```ts
 * import { sequence } from "astro:middleware";
 * import { createZitadelMiddleware } from "@zitadel/sdk-astro/server";
 *
 * export const onRequest = sequence(
 *   createZitadelMiddleware({ protectedRoutes: ["/admin*"] }),
 *   myMiddleware,
 * );
 * ```
 * @see {@link getAuth}
 */
export function createZitadelMiddleware(options: ZitadelMiddlewareOptions = {}): ZitadelMiddleware {
  const {
    projectId = PROCESS_ENV.ZITADEL_PROJECT_ID || PROCESS_ENV.PUBLIC_ZITADEL_PROJECT_ID,
    proxyPath = "/__nextgen",
    protectedRoutes = [],
    ignoredRoutes = [],
    loginPath = "/login",
    signInOptions,
    allowedAlgorithms = ["RS256", "ES256"] as const,
    clockSkewMs = 5000,
    audience,
    allowedTokenTypes = ["JWT", "at+JWT"],
    jwksTimeoutMs,
    proxyTimeoutMs = 5000,
    opaqueTokenTimeoutMs = 5000,
  } = options;
  const url = options.url || PROCESS_ENV.ZITADEL_URL || "http://localhost:8080";
  const projectSecret = options.projectSecret || PROCESS_ENV.ZITADEL_PROJECT_SECRET;

  assertLoginPath(loginPath);
  assertSignInOptions(signInOptions);

  return async (event, next) => {
    // A page that Astro renders at build has no request headers or cookies,
    // and reading them logs a warning, so it passes untouched. It is then
    // served to anyone, so one that must be protected fails the build.
    if (event.isPrerendered) {
      const { pathname } = event.url;
      if (
        !matchesRoutes(pathname, ignoredRoutes) &&
        matchesProtectedRoutes(pathname, protectedRoutes)
      ) {
        throw new Error(
          `${pathname} is in protectedRoutes but is prerendered, so anyone can read it. Add \`export const prerender = false\` to the page.`,
        );
      }
      return next();
    }

    const { pathname } = event.url;

    // Clients never send x-zitadel-auth-token: it is an internal channel. Refuse any
    // request that carries it, on every route, before anything else runs.
    if (event.request.headers.has("x-zitadel-auth-token")) {
      return new Response("Bad Request", { status: 400 });
    }

    if (matchesRoutes(pathname, ignoredRoutes)) {
      return next();
    }

    const route = proxyRoute(pathname, { proxyPath, projectId, loginPath });
    // An OAuth issuer that is not this app's project: the app answers, so its
    // origin never serves another project's issuer.
    if (route?.refused) {
      return refusedProxyResponse();
    }
    if (route) {
      return proxyRequest(event, url, route, projectId, projectSecret, proxyTimeoutMs);
    }

    return handleAuth(event, next, {
      url,
      projectId,
      protectedRoutes,
      loginPath,
      signInOptions,
      allowedAlgorithms,
      clockSkewMs,
      audience,
      allowedTokenTypes,
      jwksTimeoutMs,
      opaqueTokenTimeoutMs,
    });
  };
}

/**
 * Reads the auth state of a request inside a page, endpoint or action.
 *
 * Call it after the middleware from {@link createZitadelMiddleware} has run. The function only
 * reads `event.locals.zitadelAuth`, so it performs no verification and no network call. When
 * the middleware has not written a result, for example on a route in
 * {@link ZitadelMiddlewareOptions.ignoredRoutes} or on a prerendered page, the function returns a
 * signed-out result instead of `undefined`. The result carries the session token, so keep it on
 * the server: pass only the fields you need to a client island, because island props are
 * serialized into the page.
 *
 * Naming: Takes the framework's own request event and returns the verified result that the
 * handler stored on it. It reads and never creates, so it is called getAuth, and it is
 * synchronous because the framework has already handed over the event.
 *
 * @param event - The current Astro request event, which is `Astro` in a page and the
 *   argument of an endpoint.
 * @returns The current {@link ZitadelAuthResult}: signed in with a session, or signed out with a `null`
 *   session.
 * @example
 * ```html
 * ---
 * import { getAuth } from "@zitadel/sdk-astro/server";
 *
 * const auth = getAuth(Astro);
 * if (!auth.isAuthenticated) {
 *   return Astro.redirect("/login");
 * }
 * ---
 * <p>Hello {auth.session.userId}</p>
 * ```
 * @see {@link createZitadelMiddleware}
 */
export function getAuth(event: Pick<APIContext, "locals">): ZitadelAuthResult {
  return event.locals.zitadelAuth ?? { isAuthenticated: false, session: null };
}

/**
 * Stops a signed-out request inside a page, endpoint or action, and returns the signed-in state otherwise.
 *
 * It decides as `protectedRoutes` does: a signed-out visitor gets a `303` response whose `Location` is
 * {@link ZitadelEnsureAuthenticatedOptions.loginPath} with the page they asked for in `next`. When the session
 * could not be judged it gets a `503` response with the body `Service Unavailable` and never a redirect.
 *
 * This is the one framework-specific difference from the SvelteKit `ensureAuthenticated`. Astro cannot throw
 * a redirect out of a page, so the function returns the response instead, under the field `redirect`, and the
 * caller returns it. The field holds a response for a redirect and also for the `503`, because both stop the
 * request in the same way. The `303` is set explicitly rather than taken from `Astro.redirect()`, which
 * answers `302`, so the answer matches the other SDKs.
 *
 * Naming: Takes the framework's own request context and stops the request when the visitor is signed out, so it
 * is called ensureAuthenticated, and it is synchronous because the middleware has already read the session.
 *
 * The sign-in page defaults to the loginPath of the middleware, which the middleware stores beside the auth result.
 * An explicit `loginPath` in `options` wins over it.
 *
 * @param event - The current Astro request event, which is `Astro` in a page and the argument of an endpoint.
 * @param options - The sign-in page, and the account name, screen and team to open it with. They go
 *   on the redirect as the `account_name`, `flow_purpose` and `team_id` query parameters, the same
 *   URL that `signIn()` builds. `loginPath` defaults to that of the middleware.
 * @returns The state of the signed-in visitor, or `{ redirect }` holding the response to return from the page.
 * @throws {ZitadelRuntimeError} `E_ZITADEL_ENSURE_LOGIN_BEHIND_GUARD` when the request is for the sign-in path.
 * @throws {ZitadelRuntimeError} `E_ZITADEL_NAVIGATION_REFUSED` when `flowPurpose` is not a known
 *   purpose, `accountName` has more than 254 characters or a control or bidirectional control character, or `teamId`
 *   has more than 128 characters or a control or bidirectional control character.
 * @example
 * ```html
 * ---
 * import { ensureAuthenticated } from "@zitadel/sdk-astro/server";
 *
 * const guard = ensureAuthenticated(Astro);
 * if ("redirect" in guard) {
 *   return guard.redirect;
 * }
 * ---
 * <p>Hello {guard.session.userId}</p>
 * ```
 * @see {@link getAuth}
 */
export function ensureAuthenticated(
  event: Pick<APIContext, "locals" | "url" | "isPrerendered">,
  options: ZitadelEnsureAuthenticatedOptions = {},
):
  | ZitadelAuthState
  | {
      /**
       * The answer to return from the page.
       */
      readonly redirect: Response;
    } {
  assertRequestPage(event);
  const decision = decideEnsureAuthenticated(
    { auth: getAuth(event), undecided: event.locals.zitadelUndecided, url: event.url },
    {
      ...options,
      loginPath: options.loginPath ?? event.locals.zitadelLoginPath,
    },
  );
  if (decision.action === "redirect") {
    return { redirect: new Response(null, { status: 303, headers: { location: decision.to } }) };
  }
  if (decision.action === "unavailable") {
    return {
      redirect: new Response(ENSURE_UNAVAILABLE_TEXT, { status: ENSURE_UNAVAILABLE_STATUS }),
    };
  }
  return decision.auth;
}

/**
 * Stops a signed-in request inside a sign-in page, and lets a signed-out one stay.
 *
 * A signed-in visitor gets a `303` response whose `Location` is {@link ZitadelEnsureUnauthenticatedOptions.redirectTo}.
 * A request with a sign-in pending (`auth_request`, `flow`, or a `flow_purpose` of `profiling`,
 * `reauth` or `link_account`), a signed-out visitor and a session that could not be judged all stay,
 * and the function returns `undefined`.
 *
 * As with {@link ensureAuthenticated}, the response is returned under the field `redirect` rather than thrown,
 * because Astro cannot throw a redirect out of a page. The caller returns `redirect` when it is present.
 *
 * Naming: The mirror of {@link ensureAuthenticated}; it returns the response that stops the request when the
 * visitor is signed in.
 *
 * @param event - The current Astro request event, which is `Astro` in a page and the argument of an endpoint.
 * @param options - The page a signed-in visitor is sent to.
 * @returns `{ redirect }` holding the response to return from the page, or `undefined` when the visitor stays.
 * @throws When `redirectTo` is not a relative path that starts with a single `/`.
 * @example
 * ```html
 * ---
 * import { ensureUnauthenticated } from "@zitadel/sdk-astro/server";
 *
 * const guard = ensureUnauthenticated(Astro);
 * if (guard) {
 *   return guard.redirect;
 * }
 * ---
 * ```
 * @see {@link ensureAuthenticated}
 */
export function ensureUnauthenticated(
  event: Pick<APIContext, "locals" | "url" | "isPrerendered">,
  options: ZitadelEnsureUnauthenticatedOptions = {},
):
  | {
      /**
       * The answer to return from the page.
       */
      readonly redirect: Response;
    }
  | undefined {
  assertRequestPage(event);
  const decision = decideEnsureUnauthenticated(
    { auth: getAuth(event), undecided: event.locals.zitadelUndecided, url: event.url },
    options,
  );
  if (decision.action === "redirect") {
    return { redirect: new Response(null, { status: 303, headers: { location: decision.to } }) };
  }
  return undefined;
}

/**
 * Refuses a page that Astro renders at build, which has no request to judge.
 *
 * @param event - The Astro context of the page.
 * @throws When the page is prerendered, because every visitor would get the redirect.
 */
function assertRequestPage(event: Pick<APIContext, "url" | "isPrerendered">): void {
  if (event.isPrerendered) {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_ENSURE_PRERENDERED",
      `${event.url.pathname} is prerendered, so ensureAuthenticated() and ensureUnauthenticated() have no request to judge. Add \`export const prerender = false\` to the page.`,
    );
  }
}
