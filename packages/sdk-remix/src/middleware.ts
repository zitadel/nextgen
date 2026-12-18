import { Cookie } from "remix/headers";
import { createContextKey } from "remix/router";
import type { RequestContext } from "remix/router";
import type {
  ZitadelAuthResult,
  ZitadelMiddlewareOptions,
  ZitadelProxyRoute,
  ZitadelResolveSessionOptions,
  ZitadelServerConnection,
} from "@zitadel/sdk-core/middleware";
import { joinURL } from "ufo";

import {
  assertLoginPath,
  HOP_BY_HOP,
  INTERNAL_HEADERS,
  filterResponseHeaders,
  loginRedirectUrl,
  matchesRoutes,
  proxyRoute,
  proxySessionCookies,
  refusedProxyResponse,
  SESSION_COOKIE_CACHE_CONTROL,
  requiresProjectSecret,
  resolveSession,
  serializeSessionCookie,
} from "@zitadel/sdk-core/middleware";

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
 * The type of the middleware that {@link createZitadelMiddleware} returns.
 *
 * The type is declared structurally from the router's request context and a `next` function, so a
 * change in how the router types its middleware does not change this package's declarations.
 *
 * Use it to type a middleware that you add to the router's middleware list next to
 * {@link createZitadelMiddleware}. The middleware returns a `Promise` of a `Response` and always
 * receives the request context and the downstream `next` function.
 *
 * @example
 * ```ts
 * import type { ZitadelMiddleware } from "@zitadel/sdk-remix/server";
 *
 * export const logRequests: ZitadelMiddleware = async (context, next) => {
 *   console.log(context.request.method, context.url.pathname);
 *   return next();
 * };
 * ```
 */
export type ZitadelMiddleware = (
  context: RequestContext,
  next: () => Promise<Response>,
) => Promise<Response>;

const AUTH_KEY = createContextKey<ZitadelAuthResult>();
const CONNECTION_KEY = createContextKey<ZitadelServerConnection>();

/**
 * Builds the request headers that the proxy sends to the auth backend.
 *
 * The function copies every incoming header except the hop-by-hop and SDK-internal ones, then
 * sets the `x-forwarded-*` headers so the backend can see the real client origin. A
 * `x-forwarded-for` chain that a CDN or load balancer already set is kept, and the direct client
 * address from `context.clientAddress` is appended to it, so the backend sees the full proxy
 * path. When no chain exists, the chain starts with that address. When the platform adapter
 * cannot resolve a client address, the chain is left as received and the proxy does not fail.
 * `x-forwarded-host` and `x-forwarded-proto` are set only when absent, which preserves the values
 * that an upstream CDN injected.
 *
 * @param context - The current Remix request context.
 * @returns A `Headers` instance that is safe to forward to the backend.
 */
function buildUpstreamHeaders(context: RequestContext): Headers {
  const headers = new Headers();
  for (const [key, value] of context.request.headers) {
    const lower = key.toLowerCase();
    if (HOP_BY_HOP.has(lower) || INTERNAL_HEADERS.has(lower)) {
      continue;
    }
    headers.set(key, value);
  }

  // Always append the direct client IP to the X-Forwarded-For chain so the
  // upstream auth server sees the full proxy path. We never skip this even when
  // a chain is already present: a load balancer may have set XFF before the
  // request reached this server, and our hop must still be recorded.
  let clientIp: string | undefined;
  try {
    clientIp = (context as RequestContext & { clientAddress?: string }).clientAddress;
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
    headers.set("x-forwarded-host", context.url.host);
  }

  if (!headers.has("x-forwarded-proto")) {
    headers.set("x-forwarded-proto", context.url.protocol.replace(":", ""));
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
 * @param context - The current Remix request context.
 * @param authUrl - The base URL of the auth backend.
 * @param route - Where the request goes ({@link proxyRoute}).
 * @param projectId - The project id this app signs its users in to.
 * @param projectSecret - The project secret, or `undefined` when none is configured.
 * @param proxyTimeoutMs - The time in milliseconds after which the backend request is aborted.
 * @returns The proxied backend `Response`.
 * @throws Error when the backend does not answer within `proxyTimeoutMs` or cannot be reached.
 */
async function proxyRequest(
  context: RequestContext,
  authUrl: string,
  route: ZitadelProxyRoute,
  projectId: string | undefined,
  projectSecret: string | undefined,
  proxyTimeoutMs: number,
): Promise<Response> {
  const { url } = context;
  const suffix = route.path;
  const target = `${joinURL(authUrl, suffix)}${url.search}`;

  const method = context.request.method;
  const hasBody = !["GET", "HEAD"].includes(method);
  // Read the body eagerly so the upstream fetch receives a concrete buffer
  // rather than a streaming body (which would require the `duplex` option and
  // is not supported uniformly across platform adapters).
  const buffered = hasBody ? await context.request.arrayBuffer() : undefined;
  const body = buffered && buffered.byteLength > 0 ? buffered : undefined;

  const upstreamHeaders = buildUpstreamHeaders(context);
  for (const [name, value] of Object.entries(route.headers)) {
    upstreamHeaders.set(name, value);
  }
  const sessionCookies = proxySessionCookies(
    {
      method,
      path: suffix,
      search: url.search,
      cookie: context.request.headers.get("cookie"),
      requestUrl: url,
      forwardedProto: context.request.headers.get("x-forwarded-proto"),
      forwardedHost: context.request.headers.get("x-forwarded-host"),
    },
    projectId,
    { url: authUrl, timeoutMs: proxyTimeoutMs },
  );
  if (sessionCookies.upstreamCookie === null) {
    upstreamHeaders.delete("cookie");
  } else {
    upstreamHeaders.set("cookie", sessionCookies.upstreamCookie);
  }

  // ADR 036: attach the project secret only to the handoff exchange. On every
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
}

/**
 * Verifies the session, records the result, and either continues the request or redirects.
 *
 * The function writes the auth result to the router context, and the backend and
 * project it judged the session by to the router context, then continues the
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
 * @param context - The current Remix request context.
 * @param next - The downstream function from the middleware.
 * @param opts - The route policy and the session verification options.
 * @returns The response to send.
 */
async function handleAuth(
  context: RequestContext,
  next: () => Promise<Response>,
  opts: AuthHandlerOptions,
): Promise<Response> {
  const { protectedRoutes, loginPath, ...verification } = opts;
  const { pathname } = context.url;

  const requestCookies = new Cookie(context.request.headers.get("cookie") ?? "");
  const authHeader = context.request.headers.get("authorization");
  const bearerToken = authHeader?.startsWith("Bearer ") ? authHeader.slice(7) : null;
  const {
    auth,
    undecided,
    cookies: sessionCookies,
  } = await resolveSession(
    {
      bearer: bearerToken,
      cookie: (name) => requestCookies.get(name) ?? undefined,
      requestUrl: context.url,
      forwardedProto: context.request.headers.get("x-forwarded-proto"),
      forwardedHost: context.request.headers.get("x-forwarded-host"),
    },
    verification,
  );

  context.set(AUTH_KEY, auth);
  context.set(CONNECTION_KEY, { url: verification.url, projectId: verification.projectId });

  // The backend could not say whether the session is live. The user may well
  // be signed in, so a protected route answers 503 rather than send them to
  // the login page.
  if (undecided && matchesRoutes(pathname, protectedRoutes)) {
    return new Response("Service Unavailable", { status: 503 });
  }

  // A dead session's cookie is cleared so the browser stops replaying it, and a
  // session of this project still under the shared name is copied to the
  // project's own cookie. A live session that signs no one in here (an
  // anonymous one, whose sign-in may still complete, or one of another project)
  // keeps its cookie, and so does one the backend gave no verdict on.
  if (!auth.isAuthenticated && matchesRoutes(pathname, protectedRoutes)) {
    const headers = new Headers({ location: loginRedirectUrl(loginPath, context.url).toString() });
    for (const cookie of sessionCookies) {
      headers.append("set-cookie", serializeSessionCookie(cookie));
    }
    if (sessionCookies.length > 0) {
      headers.set("cache-control", SESSION_COOKIE_CACHE_CONTROL);
    }
    return new Response(null, { status: 302, headers });
  }

  const response = await next();
  if (sessionCookies.length === 0) {
    return response;
  }
  // The headers of a response that a page built may be immutable, so the
  // cookies go onto a copy that is always safe to change.
  const answer = new Response(response.body, response);
  for (const cookie of sessionCookies) {
    answer.headers.append("set-cookie", serializeSessionCookie(cookie));
  }
  answer.headers.set("cache-control", SESSION_COOKIE_CACHE_CONTROL);
  return answer;
}

/**
 * Creates the middleware that proxies the auth backend, verifies sessions and protects routes.
 *
 * The middleware is the server half of Zitadel sign-in. It exists so the browser only ever talks
 * to your own origin, so the project secret never leaves the server, and so every request knows
 * whether the visitor is signed in. Create it once per app and add it to the router's middleware
 * list, before any route that reads the session.
 *
 * For each request the middleware, in order:
 *
 * 1. answers `400` to any request that carries `x-zitadel-auth-token`. The header is an internal
 *    channel that only the SDK writes after verifying a session, so a client has no reason to send
 *    it, and refusing it outright is safer than removing it, because no framework's header
 *    mutability matters then. The check covers every route, including ignored routes and the
 *    proxy path;
 * 2. passes requests that match {@link ZitadelMiddlewareOptions.ignoredRoutes} straight to
 *    `next`, without proxying, verification or storing a result on the router context;
 * 3. proxies requests under {@link ZitadelMiddlewareOptions.proxyPath} to
 *    {@link ZitadelMiddlewareOptions.url}, so the browser talks to the auth backend same-origin.
 *    The project secret is attached as the bearer on the `POST /sessions/exchange` handoff alone
 *    and never reaches the browser;
 * 4. verifies the session token against the server's JWKS with Web Crypto, or asks the backend
 *    about an opaque token, and stores the result on the router context. On a protected
 *    route with no session it redirects to {@link ZitadelMiddlewareOptions.loginPath} with the
 *    requested path in `?next=`, so the user returns there after signing in. When the backend
 *    cannot say whether the session is live, a protected route answers `503` instead of sending a
 *    possibly signed-in user to the login page.
 *
 * A session counts only in the app's own project, so a session of another project on the same
 * host does not sign anyone in.
 *
 * Settings that are left out fall back to the environment. Pass the values from `process.env` in,
 * as in the example, so the router is built from explicit settings. An empty value counts as unset. The
 * fallbacks are `ZITADEL_URL` for `url` (then `http://localhost:8080`), `ZITADEL_PROJECT_SECRET`
 * for `projectSecret`, and `ZITADEL_PROJECT_ID` and then `PUBLIC_ZITADEL_PROJECT_ID` for
 * `projectId`. Without a `projectSecret` the session handoff cannot be exchanged. The values are
 * read once, when the middleware is created, so they do not change afterwards.
 *
 * The middleware uses only Web APIs, which are `fetch`, Web Crypto and `AbortSignal.timeout`, and
 * reads `process.env` only when `process` exists. It therefore runs on Cloudflare Workers and
 * other edge adapters.
 *
 * Naming: Remix calls this layer middleware: it is one entry of the router's middleware list, so the
 * name ends in Middleware and the call reads `middleware: [createZitadelMiddleware(...)]`. It is a
 * factory, called once to return the middleware, so it starts with create.
 *
 * Remix gives middleware no client address, so the direct client IP joins the X-Forwarded-For chain only
 * when something installs `clientAddress` on the request context; otherwise the platform proxy's
 * header is forwarded unchanged.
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
 * @returns A middleware of type {@link ZitadelMiddleware}.
 * @throws Error when `loginPath` is not a relative path that starts with a single `/`, because an
 *   absolute or protocol-relative URL would let the login redirect leave the app, which is an
 *   open redirect.
 * @example
 * ```ts
 * import { createRouter } from "remix/router";
 * import { createZitadelMiddleware } from "@zitadel/sdk-remix/server";
 *
 * export const router = createRouter({
 *   middleware: [
 *     createZitadelMiddleware({
 *       url: process.env.ZITADEL_URL,
 *       projectId: process.env.ZITADEL_PROJECT_ID,
 *       projectSecret: process.env.ZITADEL_PROJECT_SECRET,
 *       protectedRoutes: ["/admin*", "/dashboard*"],
 *       loginPath: "/login",
 *     }),
 *   ],
 * });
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

  return async (context, next) => {
    const { pathname } = context.url;

    // Clients never send x-zitadel-auth-token: it is an internal channel. Refuse any
    // request that carries it, on every route, before anything else runs.
    if (context.request.headers.has("x-zitadel-auth-token")) {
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
      return proxyRequest(context, url, route, projectId, projectSecret, proxyTimeoutMs);
    }

    return handleAuth(context, next, {
      url,
      projectId,
      protectedRoutes,
      loginPath,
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
 * reads the auth result that the middleware stored on the router context, so it performs no
 * verification and no network call. When the middleware has not written a result, for example on a
 * route in {@link ZitadelMiddlewareOptions.ignoredRoutes}, the function returns a
 * signed-out result instead of `undefined`. The result carries the session token, so keep it on
 * the server: pass only the fields you need to a client island, because island props are
 * serialized into the page.
 *
 * Naming: Takes the framework's own request context and returns the verified result that the
 * handler stored on it. It reads and never creates, so it is called getAuth, and it is
 * synchronous because the framework has already handed over the context.
 *
 * @param context - The router request context that the middleware stored the auth result on, such as
 *   the context an action receives.
 * @returns The current {@link ZitadelAuthResult}: signed in with a session, or signed out with a `null`
 *   session.
 * @example
 * ```ts
 * import { getAuth } from "@zitadel/sdk-remix/server";
 *
 * export function profile(context) {
 *   const auth = getAuth(context);
 *   if (!auth.isAuthenticated) {
 *     return new Response(null, { status: 302, headers: { location: "/login" } });
 *   }
 *   return new Response(`Hello ${auth.session.userId}`);
 * }
 * ```
 * @see {@link createZitadelMiddleware}
 */
export function getAuth(context: Pick<RequestContext, "get">): ZitadelAuthResult {
  return context.get(AUTH_KEY) ?? { isAuthenticated: false, session: null };
}

/**
 * Reads the backend and project that the middleware judged this request by.
 *
 * @param context - The current Remix request context.
 * @returns The connection that {@link createZitadelMiddleware} stored, or `undefined` when the
 *   middleware did not run for this request.
 */
export function getConnection(
  context: Pick<RequestContext, "get">,
): ZitadelServerConnection | undefined {
  return context.get(CONNECTION_KEY);
}
