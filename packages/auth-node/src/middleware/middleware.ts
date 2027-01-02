import type { ZitadelDialect, ZitadelPrincipal } from "../dialect/dialect.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import { ZitadelResourceUrl, type ZitadelTeamId } from "../identifier/identifier.ts";
import {
  approvedCaller,
  approvedPrincipal,
  claimCaller,
  openSession,
  refusal,
  sessionCookies,
  withSessionCookies,
  type ZitadelGuardContext,
} from "../guard/guard.ts";
import type { ZitadelLogin } from "../login/login.ts";
import { hostedProxyPath, wellKnownPath } from "../proxy/proxy.ts";
import { carriesToken } from "../proof/dpop.ts";
import type { ZitadelLogout, ZitadelLogoutReceiver } from "../logout/logout.ts";
import type { ZitadelSessions, ZitadelUserSession } from "../session/session.ts";
import { publishLog } from "../telemetry/channel.ts";

/**
 * Loads the session, renews it before the handler runs, and writes its cookies.
 *
 * @example
 * ```ts
 * await auth.middleware().handle(request, handler);
 * ```
 */
export class ZitadelSessionMiddleware {
  readonly #sessions: ZitadelSessions;

  readonly #dialect: ZitadelDialect | undefined;

  /**
   * With a dialect, the handler also receives the caller.
   */
  constructor(sessions: ZitadelSessions, dialect?: ZitadelDialect) {
    this.#sessions = sessions;
    this.#dialect = dialect;
  }

  /** @internal */
  opens(sessions: unknown): boolean {
    return sessions === this.#sessions;
  }

  async handle(
    request: Request,
    next: (request: Request, context: ZitadelGuardContext) => Promise<Response>,
  ): Promise<Response> {
    const hosted = this.#sessions.hosted !== undefined;
    // The routes of the hosted login handle their cookies themselves.
    if (hosted && ownRoute(new URL(request.url).pathname)) {
      return next(request, { signal: request.signal });
    }
    if (carriesToken(request)) {
      return next(request, { principal: approvedPrincipal(request), signal: request.signal });
    }
    // A cookie of another site must not act for the user, so the handler runs without one.
    if (!safeMethods.has(request.method) && isCrossSite(request, undefined, hostOf)) {
      return next(request, { signal: request.signal });
    }
    let session: ZitadelUserSession | undefined;
    try {
      ({ session } = await openSession(this.#sessions, request));
    } catch (error) {
      // A refused renewal means that the user is logged out. The handler decides.
      // A hosted session that could not be checked does not stop a public page.
      const open = hosted && ZitadelAuthError.is(error, "server_unavailable");
      if (!open && !ZitadelAuthError.is(error, "renewal_refused")) {
        const refused = refusal(error);
        publishLog("info", refused.code);
        return new Response(null, { status: refused.status, headers: refused.headers });
      }
    }
    let usable = true;
    try {
      session?.accessToken();
    } catch (error) {
      usable = false;
      // In the minute after expiry another server can still be renewing.
      if (ZitadelAuthError.is(error, "try_again")) {
        const headers = { "retry-after": "5" };
        const response = new Response(null, { status: 503, headers });
        return withSessionCookies(response, sessionCookies(request));
      }
    }
    let principal: ZitadelPrincipal | undefined;
    try {
      principal = usable ? this.#dialect && session?.principal(this.#dialect) : undefined;
    } catch {
      // A guard decides about a session that names no caller.
    }
    const kept = approvedCaller(request);
    if (!claimCaller(request, principal, session)) {
      publishLog("info", "permission_missing");
      const response = new Response(null, { status: 403 });
      return withSessionCookies(response, sessionCookies(request));
    }
    return withSessionCookies(
      await next(request, {
        principal: principal === undefined ? undefined : (kept ?? principal),
        session,
        signal: request.signal,
      }),
      sessionCookies(request),
    );
  }
}

const safeMethods = new Set(["GET", "HEAD", "OPTIONS", "TRACE"]);

function hostOf(request: Request): string {
  return new URL(request.url).host;
}

function ownRoute(path: string): boolean {
  return (
    path.startsWith(`${hostedProxyPath}/`) ||
    path.startsWith(wellKnownPath) ||
    path === "/auth/logout"
  );
}

// 303 after a login or a logout, so the browser goes on with a GET.
function redirect(location: string, cookies: readonly string[], status: 302 | 303): Response {
  return withSessionCookies(
    new Response(null, { status, headers: { location, "cache-control": "no-store" } }),
    cookies,
  );
}

const formLimit = 16 * 1024;

// The fields of a small form body. A larger one counts as empty.
async function formFields(request: Request): Promise<URLSearchParams> {
  const type = request.headers.get("content-type") ?? "";
  if (!type.startsWith("application/x-www-form-urlencoded") || request.body === null) {
    return new URLSearchParams();
  }
  const chunks: Uint8Array[] = [];
  let size = 0;
  for await (const chunk of request.body) {
    size += chunk.byteLength;
    if (size > formLimit) {
      return new URLSearchParams();
    }
    chunks.push(chunk);
  }
  return new URLSearchParams(await new Blob(chunks as Uint8Array<ArrayBuffer>[]).text());
}

/**
 * Refuses a receiver that has no handler, and a name that no request can match.
 *
 * @throws ZitadelAuthError `config_invalid`.
 *
 * @example
 * ```ts
 * checkReceivers({ "backchannel-logout": logout.backChannel() });
 * ```
 */
export function checkReceivers(receivers: Readonly<Record<string, ZitadelLogoutReceiver>>): void {
  for (const [name, receiver] of Object.entries(receivers)) {
    if (typeof receiver?.receive !== "function" || !/^[^/{}?#][^{}?#]*$/.test(name)) {
      throw new ZitadelAuthError("config_invalid", { field: "logoutReceivers" });
    }
  }
}

// A form of another site must not act for the user. Without a fixed address,
// the browser's own statement decides, else the host.
function isCrossSite(
  request: Request,
  redirectUrl: string | undefined,
  host: (request: Request) => string,
): boolean {
  const site = request.headers.get("sec-fetch-site");
  const origin = request.headers.get("origin");
  if (site !== null && site !== "same-origin" && site !== "none") {
    return true;
  }
  if (origin === null) {
    return false;
  }
  if (redirectUrl !== undefined) {
    return origin !== new URL(redirectUrl).origin;
  }
  return site === null && URL.parse(origin)?.host !== host(request);
}

/**
 * The routes of the library, next to the callback address: `login`, `callback`,
 * `logout`, `logout/callback` and the logout receivers. `logout` takes POST only.
 *
 * @example
 * ```ts
 * const response = await auth.routes()(request);
 * ```
 */
export class ZitadelRouteHandler {
  readonly #parts: {
    readonly redirectUrl?: string | undefined;
    readonly host?: ((request: Request) => string) | undefined;
    readonly login?: ZitadelLogin | undefined;
    readonly logout: ZitadelLogout;
    readonly receivers?: Readonly<Record<string, ZitadelLogoutReceiver>> | undefined;
    readonly proxy?: ((request: Request) => Promise<Response>) | undefined;
  };

  constructor(parts: {
    /**
     * The public address of the callback. A hosted session needs none, and then
     * the routes are below `/auth/`.
     */
    readonly redirectUrl?: string | undefined;
    /**
     * The host under which the browser reached the application, without a
     * `redirectUrl`. Default: that of the request.
     */
    readonly host?: ((request: Request) => string) | undefined;
    /**
     * Without it there is no `login` and no `callback` route, as with a hosted
     * session.
     */
    readonly login?: ZitadelLogin | undefined;
    readonly logout: ZitadelLogout;
    /**
     * Serves the reserved path of the web components.
     */
    readonly proxy?: ((request: Request) => Promise<Response>) | undefined;
    /**
     * Extra receivers, by their path below the base of the routes.
     */
    readonly receivers?: Readonly<Record<string, ZitadelLogoutReceiver>> | undefined;
  }) {
    checkReceivers(parts.receivers ?? {});
    this.#parts = parts;
  }

  async handle(request: Request): Promise<Response> {
    const { redirectUrl, login, logout, receivers = {} } = this.#parts;
    const { host = (one: Request) => new URL(one.url).host, proxy } = this.#parts;
    const hosted = proxy !== undefined;
    // The routes of the hosted login have fixed paths.
    const callback = hosted ? undefined : new URL(redirectUrl as string).pathname;
    const base = callback?.slice(0, callback.lastIndexOf("/") + 1) ?? "/auth/";
    const url = new URL(request.url);
    const path = url.pathname;
    const is = (name: string, method: string): boolean =>
      path === `${base}${name}` && request.method === method;
    if (hosted && (path.startsWith(`${hostedProxyPath}/`) || path.startsWith(wellKnownPath))) {
      return proxy(request);
    }
    try {
      if (login !== undefined && path === callback && request.method === "GET") {
        // The logout callback can share the last segment, so it is matched first.
        if (!is("logout/callback", "GET")) {
          const result = await login.finish(request);
          return redirect(result.returnTo, result.cookies, 303);
        }
      }
      if (login !== undefined && is("login", "GET")) {
        const returnTo = url.searchParams.get("return_to") ?? undefined;
        const loginHint = url.searchParams.get("login_hint") ?? undefined;
        const team = url.searchParams.get("team") ?? undefined;
        const resource = url.searchParams.get("resource") ?? undefined;
        let resources: ZitadelResourceUrl[] | undefined;
        try {
          resources = resource === undefined ? undefined : [ZitadelResourceUrl.from(resource)];
        } catch {
          // The browser sent it, so it is not a fault of the configuration.
          return new Response("config_invalid", {
            status: 400,
            headers: { "cache-control": "no-store" },
          });
        }
        const found = await login.start(
          { returnTo, loginHint, team: team as ZitadelTeamId | undefined, resources },
          { request, signal: request.signal },
        );
        return redirect(found.location, found.cookies, 302);
      }
      if (is("logout", "POST")) {
        // A cross-site form must not log the user out.
        if (isCrossSite(request, redirectUrl, host)) {
          return new Response(null, { status: 403 });
        }
        const form = await formFields(request);
        const returnTo = form.get("return_to") ?? url.searchParams.get("return_to") ?? undefined;
        const found = await logout.start(
          request,
          { returnTo, revokeTokens: true },
          { signal: request.signal },
        );
        return redirect(found.location, found.cookies, 303);
      }
      if (!hosted && is("logout/callback", "GET")) {
        const found = await logout.finish(request);
        return redirect(found.location, found.cookies, 303);
      }
      for (const [name, receiver] of Object.entries(receivers)) {
        if (path === `${base}${name}`) {
          return await receiver.receive(request);
        }
      }
      return new Response(null, { status: 404 });
    } catch (error) {
      if (!ZitadelAuthError.is(error)) {
        throw error;
      }
      const status = error.httpStatus;
      return new Response(error.code, { status, headers: { "cache-control": "no-store" } });
    }
  }
}
