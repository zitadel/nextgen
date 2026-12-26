import { ZitadelAuthError } from "../failure/failure.ts";
import { ZitadelResourceUrl, type ZitadelTeamId } from "../identifier/identifiers.ts";
import { openSession, refusal, sessionCookies, type ZitadelGuardContext } from "../guard/guard.ts";
import type { ZitadelLogin } from "../login/login.ts";
import { hostedProxyPath } from "../proxy/proxy.ts";
import type { ZitadelLogout, ZitadelLogoutReceiver } from "../logout/logout.ts";
import { withCookies, type ZitadelSessions, type ZitadelUserSession } from "../session/session.ts";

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

  constructor(sessions: ZitadelSessions) {
    this.#sessions = sessions;
  }

  async handle(
    request: Request,
    next: (request: Request, context: ZitadelGuardContext) => Promise<Response>,
  ): Promise<Response> {
    let session: ZitadelUserSession | undefined;
    try {
      ({ session } = await openSession(this.#sessions, request));
    } catch (error) {
      // A refused renewal means that the user is logged out. The handler decides.
      if (!ZitadelAuthError.is(error, "renewal_refused")) {
        const refused = refusal(error);
        return new Response(null, { status: refused.status, headers: refused.headers });
      }
    }
    try {
      session?.accessToken();
    } catch (error) {
      // In the minute after expiry another server can still be renewing.
      if (ZitadelAuthError.is(error, "try_again")) {
        const headers = { "retry-after": "1" };
        return withCookies(new Response(null, { status: 503, headers }), sessionCookies(request));
      }
    }
    return withCookies(
      await next(request, { session, signal: request.signal }),
      sessionCookies(request),
    );
  }
}

function redirect(location: string, cookies: readonly string[]): Response {
  return withCookies(
    new Response(null, { status: 302, headers: { location, "cache-control": "no-store" } }),
    cookies,
  );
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
    readonly redirectUrl: string;
    readonly login?: ZitadelLogin | undefined;
    readonly logout: ZitadelLogout;
    readonly receivers?: Readonly<Record<string, ZitadelLogoutReceiver>> | undefined;
    readonly proxy?: ((request: Request) => Promise<Response>) | undefined;
  };

  constructor(parts: {
    readonly redirectUrl: string;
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
    this.#parts = parts;
  }

  async handle(request: Request): Promise<Response> {
    const { redirectUrl, login, logout, receivers = {} } = this.#parts;
    const callback = new URL(redirectUrl).pathname;
    const base = callback.slice(0, callback.lastIndexOf("/") + 1);
    const url = new URL(request.url);
    const path = url.pathname;
    const is = (name: string, method: string): boolean =>
      path === `${base}${name}` && request.method === method;
    if (this.#parts.proxy !== undefined && path.startsWith(`${hostedProxyPath}/`)) {
      return this.#parts.proxy(request);
    }
    try {
      if (login !== undefined && path === callback && request.method === "GET") {
        // The logout callback can share the last segment, so it is matched first.
        if (!is("logout/callback", "GET")) {
          const result = await login.finish(request);
          return redirect(result.returnTo, result.cookies);
        }
      }
      if (login !== undefined && is("login", "GET")) {
        const returnTo = url.searchParams.get("returnTo") ?? undefined;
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
          { returnTo, team: team as ZitadelTeamId | undefined, resources },
          { request, signal: request.signal },
        );
        return redirect(found.location, found.cookies);
      }
      if (is("logout", "POST")) {
        // A cross-site form must not log the user out.
        const origin = request.headers.get("origin");
        if (origin !== null && origin !== new URL(redirectUrl).origin) {
          return new Response(null, { status: 403 });
        }
        const found = await logout.start(request, {}, { signal: request.signal });
        return redirect(found.location, found.cookies);
      }
      if (is("logout/callback", "GET")) {
        const found = await logout.finish(request);
        return redirect(found.location, found.cookies);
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
