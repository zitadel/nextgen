import "server-only";

import { getZitadelConfig } from "@zitadel/sdk-core/config";
import {
  checkOpaqueSessionToken,
  decideEnsureAuthenticated,
  decideEnsureUnauthenticated,
  ZitadelRuntimeError,
  type ZitadelEnsureAuthenticatedOptions,
  type ZitadelEnsureUnauthenticatedOptions,
  jwtNamesProject,
  type ZitadelServerConnection,
} from "@zitadel/sdk-core/middleware";
import { joinURL } from "ufo";
import { headers } from "next/headers";
import { cache } from "react";

import type { ZitadelAuthResult, ZitadelAuthState, ZitadelMiddlewareOptions } from "./types.js";

import { isJwtShaped, verifyJwt } from "./lib/jwt.js";

/**
 * Options for {@link getAuth}, the token-verification subset of the middleware options.
 *
 * The middleware verifies a session token before it tunnels it, and {@link getAuth} verifies it
 * again, so both must apply the same rules. When the middleware runs with custom verification
 * settings, such as a non-default `audience` or `allowedAlgorithms`, pass the same values here.
 * Otherwise a token the middleware accepted can fail re-verification in {@link getAuth} and render
 * as signed out, with only a console warning to explain it. Each option has the meaning and the
 * default documented on {@link ZitadelMiddlewareOptions}.
 *
 * @example
 * ```ts
 * import { getAuth, type ZitadelAuthOptions } from "@zitadel/sdk-next/server";
 *
 * const options: ZitadelAuthOptions = {
 *   projectId: process.env.ZITADEL_PROJECT_ID,
 *   audience: "https://api.example.com",
 * };
 * const session = await getAuth(options);
 * ```
 */
export type ZitadelAuthOptions = Pick<
  ZitadelMiddlewareOptions,
  | "url"
  | "projectId"
  | "allowedAlgorithms"
  | "clockSkewMs"
  | "audience"
  | "allowedTokenTypes"
  | "jwksTimeoutMs"
  | "opaqueTokenTimeoutMs"
>;

/**
 * Checks an opaque (non-JWT) session token against the backend's `GET /api/v1/projects/{project_id}/sessions/me`, held
 * to `projectId`.
 *
 * It wraps `checkOpaqueSessionToken` from `@zitadel/sdk-core`, which the middleware uses too, in
 * React's `cache()`. Many components that call {@link getAuth} in the same render pass then share a
 * single backend round trip. The arguments are primitives on purpose, because `cache()` memoizes
 * by argument identity: an options object would defeat the deduplication.
 */
const checkOpaqueSession = cache(
  (token: string, issuerUrl: string, timeoutMs: number, projectId: string) =>
    checkOpaqueSessionToken({ token, issuerUrl, timeoutMs, projectId }),
);

/**
 * The auth state of a request and whether the backend gave no verdict on its session.
 */
interface ZitadelAuthRead {
  /**
   * The auth state, signed out when the session could not be verified.
   */
  readonly auth: ZitadelAuthResult;
  /**
   * Whether the backend gave no verdict on an opaque session token, the same case `resolveSession` reports as `undecided`.
   */
  readonly undecided: boolean;
}

/**
 * Reads and verifies the auth state of the current request, and reports whether it could be judged.
 *
 * @param options - Verification settings, which must match the middleware's.
 * @returns The auth state and whether the backend gave no verdict.
 */
async function readAuth(options: ZitadelAuthOptions): Promise<ZitadelAuthRead> {
  const headerStore = await headers();
  const token = headerStore.get("x-zitadel-auth-token");

  if (!token) {
    return { auth: { isAuthenticated: false, session: null }, undecided: false };
  }

  const {
    allowedAlgorithms = ["RS256", "ES256"] as const,
    clockSkewMs = 5000,
    audience,
    allowedTokenTypes = ["JWT", "at+JWT"],
    jwksTimeoutMs,
    opaqueTokenTimeoutMs = 5000,
  } = options;
  const { url, projectId } = authConnection(options);

  if (!projectId) {
    warnMissingProject();
    return { auth: { isAuthenticated: false, session: null }, undecided: false };
  }

  if (isJwtShaped(token)) {
    const payload = await verifyJwt(token, {
      issuerUrl: url,
      allowedAlgorithms,
      clockSkewMs,
      audience,
      allowedTokenTypes,
      jwksTimeoutMs,
    });

    if (payload?.sub && jwtNamesProject(payload, projectId)) {
      return {
        undecided: false,
        auth: {
          isAuthenticated: true,
          session: {
            userId: payload.sub,
            identifier: payload.email ?? null,
            identifierProperty: null,
            display: payload.name ?? null,
            token,
          },
        },
      };
    }

    if (payload?.sub) {
      // Verified, but issued for another project: not a user of this one.
      return { auth: { isAuthenticated: false, session: null }, undecided: false };
    }

    console.warn(
      "[zitadel] getAuth(): rejected an x-zitadel-auth-token header that failed JWT " +
        "verification. If this route is not covered by the middleware matcher, this was " +
        "a forged client header; otherwise check that getAuth() and the middleware use the " +
        `same verification options and that the JWKS endpoint at ${joinURL(url, "/auth/keys")} is reachable.`,
    );
    return { auth: { isAuthenticated: false, session: null }, undecided: false };
  }

  // A refused session, an anonymous one and one of another project read as
  // signed out here. So does a check without a verdict, which
  // `checkOpaqueSessionToken` logs with its cause.
  const check = await checkOpaqueSession(token, url, opaqueTokenTimeoutMs, projectId);
  if (check.verdict === "live" && check.session.userId) {
    return {
      undecided: false,
      auth: {
        isAuthenticated: true,
        session: {
          userId: check.session.userId,
          identifier: check.session.identifier,
          identifierProperty: check.session.identifierProperty,
          display: check.session.display,
          token,
        },
      },
    };
  }
  return {
    auth: { isAuthenticated: false, session: null },
    undecided: check.verdict === "undecided",
  };
}

/**
 * Reads and verifies the auth state in a React Server Component or a Next.js Route Handler.
 *
 * The middleware tunnels the session token to the render on the internal `x-zitadel-auth-token`
 * request header, and this function verifies the token before it trusts it. The header alone is
 * never proof of anything, so every value it reads is verified:
 *
 * - A JWT is verified cryptographically: signature through the JWKS, issuer, expiry, and the
 *   algorithm and type allow-lists, by the same rules and defaults as the middleware. The JWKS is
 *   cached in the process, so this adds no backend round trip after the first call.
 * - An opaque encrypted token is checked against the backend's `GET /api/v1/projects/{project_id}/sessions/me`, which
 *   also supplies the identity (`userId`, `identifier`, `identifierProperty`, `display`). The
 *   check is deduplicated per render pass through React `cache()`, so many calls cost one request.
 *
 * Off a protected route the middleware hands an opaque token on unchecked, so a page that never
 * reads the session costs no backend call. There this function is the one check, and a page that
 * calls it pays one request for a live session. On a protected route the middleware has already
 * checked the token, so the render checks it a second time.
 *
 * A session counts only in the app's own project. The project is `options.projectId`, else
 * `ZITADEL_PROJECT_ID`, else `NEXT_PUBLIC_ZITADEL_PROJECT_ID`, else the project of
 * `configureZitadel()` when it has run in this server runtime. A JWT must name the project in
 * `aud`. An opaque token must belong to a session of that project. A session of another project on
 * the same host reads as signed out, because a browser sends one host's cookies to every app on
 * it. With no project known, nobody is signed in and the first call logs a warning. A middleware
 * built with {@link createProxy} holds sessions to `config.projectId`, so pass the same project
 * here unless it comes from one of those variables. The middleware's handle may not be configured
 * in the server runtime, which is why the project is not taken from it automatically.
 *
 * A header value that fails verification reads as signed out. A backend that answers with an
 * unexpected status, or does not answer within `opaqueTokenTimeoutMs`, also reads as signed out
 * and is logged, so a broken proxy or an unreachable backend can be told apart from a missing
 * session. A failed JWT check logs a warning that names the usual causes: a forged header on a
 * route the `matcher` does not cover, an unreachable JWKS endpoint, or verification options that
 * differ from the middleware's.
 *
 * Matcher precondition: the middleware tunnels the token only on routes its `matcher` covers. On
 * an uncovered route the cookie never reaches this function, so it reports signed out even when a
 * live session exists, and the middleware cannot refuse a client-forged header there either. Make
 * the `matcher` cover every route that calls this function. The recommended pattern covers every
 * route except the Next.js build files. For app chrome such as headers and account menus, read the
 * session in the browser with `useSession` from
 * `@zitadel/sdk-next/components` instead, which works on any page.
 *
 * The `x-zitadel-auth-token` header is set only by the middleware on the server, so a client-sent
 * header never reaches this read on a covered route. A JWT in it that fails verification therefore
 * came from a route the `matcher` leaves out, the JWKS endpoint is unreachable from this server, or
 * this read runs with verification options (such as `audience`) that differ from the middleware's.
 *
 * The backend URL comes from `options.url`, else the `ZITADEL_URL` environment variable the
 * middleware reads, else `http://localhost:8080`. An empty value counts as unset. Reading
 * `headers()` makes the route dynamic, so a page that calls this function is rendered per request and cannot be statically generated.
 *
 * This module is server-only. Importing it, or the package root, from a client component fails
 * the build. Client components read the state through {@link useAuth} from
 * `@zitadel/sdk-next/react` or through `useSession` from `@zitadel/sdk-next/components`.
 *
 * Naming: getAuth() reads the request from the async context that Next.js provides (headers()), so
 * it takes no request argument and is async. The other SDKs' getAuth(event) are synchronous and
 * need the framework's event handed to them, which is why the two names differ.
 *
 * @param options - Verification settings, which must match the middleware's; see
 *   {@link ZitadelAuthOptions}.
 * @returns The current {@link ZitadelAuthResult}. The `session.token` is the raw session token, for
 *   calling upstream APIs from the server. Never forward it into a client component:
 *   {@link ZitadelProvider} strips it for you.
 *
 * @example
 * ```tsx
 * import { getAuth } from "@zitadel/sdk-next/server";
 *
 * export default async function Page() {
 *   const session = await getAuth();
 *   if (!session.isAuthenticated) {
 *     return <p>Not signed in</p>;
 *   }
 *   return <p>Hello {session.session.userId}</p>;
 * }
 * ```
 */
export async function getAuth(options: ZitadelAuthOptions = {}): Promise<ZitadelAuthResult> {
  return (await readAuth(options)).auth;
}

/**
 * Stops a signed-out request in a Server Component, Route Handler or Server Action, and returns the signed-in state otherwise.
 *
 * It decides as `protectedRoutes` does: a signed-out visitor is redirected with `redirect()` from
 * `next/navigation` to {@link ZitadelEnsureAuthenticatedOptions.loginPath} with the page they asked for in
 * `next`.
 *
 * That `loginPath` defaults to the `loginPath` of the middleware, which the middleware hands to the render on the
 * internal `x-zitadel-ensure-login-path` header, and to `/login` when neither sets one. Next.js adds the
 * `basePath` of the app to the target of `redirect()`, so the middleware leaves it out of the `loginPath` it
 * hands on, and an explicit `loginPath` here leaves it out too. The middleware also hands on the `basePath` on
 * `x-zitadel-ensure-base-path`, for {@link ZitadelEnsureAuthenticatedOptions.basePath}.
 *
 * `redirect()` answers `307` in a Route Handler and `303` in a Server Action, and Next.js lets no caller choose.
 * When the session could not be judged it never redirects and throws `E_ZITADEL_ENSURE_SESSION_UNKNOWN`, because
 * Next.js cannot answer `503` from a page. The middleware hands the visited URL to the render on the internal
 * `x-zitadel-request-url` header, so the middleware `matcher` must cover the route, as it must for {@link getAuth}.
 *
 * Naming: Reads the request from the async context that Next.js provides, so it takes no request argument and is
 * async, like {@link getAuth}.
 *
 * @param options - The sign-in page, and the account name, screen and team to open it with. They go
 *   on the redirect as the `account_name`, `flow_purpose` and `team_id` query parameters, the same
 *   URL that `signIn()` builds. It defaults to the `loginPath` of the middleware. The verification
 *   settings are those of {@link getAuth}.
 * @returns The state of the signed-in visitor, so `session` needs no null check.
 * @throws {ZitadelRuntimeError} `E_ZITADEL_ENSURE_LOGIN_BEHIND_GUARD` when the request is for the sign-in path, and `E_ZITADEL_ENSURE_SESSION_UNKNOWN` when the session could not be judged.
 * @throws {ZitadelRuntimeError} `E_ZITADEL_NAVIGATION_REFUSED` when `flowPurpose` is not a known
 *   purpose, `accountName` has more than 254 characters or a control character, or `teamId`
 *   has more than 128 characters or a control character.
 * @example
 * ```tsx
 * import { ensureAuthenticated } from "@zitadel/sdk-next/server";
 *
 * export default async function Page() {
 *   const { session } = await ensureAuthenticated();
 *   return <p>Hello {session.userId}</p>;
 * }
 * ```
 * @see {@link getAuth}
 */
export async function ensureAuthenticated(
  options: ZitadelAuthOptions & ZitadelEnsureAuthenticatedOptions = {},
): Promise<ZitadelAuthState> {
  const { auth, undecided } = await readAuth(options);
  const decision = decideEnsureAuthenticated(
    { auth, undecided, url: await requestUrl() },
    {
      loginPath: options.loginPath ?? (await requestLoginPath()),
      basePath: options.basePath ?? (await requestBasePath()),
      pageUrl: options.pageUrl,
      accountName: options.accountName,
      flowPurpose: options.flowPurpose,
      teamId: options.teamId,
    },
  );
  if (decision.action === "redirect") {
    const { redirect } = await import("next/navigation");
    return redirect(decision.to);
  }
  if (decision.action === "unavailable") {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_ENSURE_SESSION_UNKNOWN",
      "ensureAuthenticated() could not tell whether a user is signed in, so it did not redirect. Catch this error in a Route Handler to answer 503, or let the error boundary show it.",
    );
  }
  return decision.auth;
}

/**
 * Stops a signed-in request in a Server Component, Route Handler or Server Action of a sign-in page.
 *
 * A signed-in visitor is redirected with `redirect()` from `next/navigation` to
 * {@link ZitadelEnsureUnauthenticatedOptions.redirectTo}. A request with a sign-in pending
 * (`auth_request`, `flow` or `flow_purpose`), a signed-out visitor and a session that could not be
 * judged all stay.
 *
 * Naming: The mirror of {@link ensureAuthenticated}; it stops the request when the visitor is signed in.
 *
 * @param options - The page a signed-in visitor is sent to, and the verification settings of {@link getAuth}.
 * @throws When `redirectTo` is not a relative path that starts with a single `/`.
 * @example
 * ```tsx
 * import { ZitadelLogin } from "@zitadel/sdk-next/components";
 * import { ensureUnauthenticated } from "@zitadel/sdk-next/server";
 *
 * export default async function Page() {
 *   await ensureUnauthenticated();
 *   return <ZitadelLogin />;
 * }
 * ```
 * @see {@link ensureAuthenticated}
 */
export async function ensureUnauthenticated(
  options: ZitadelAuthOptions & ZitadelEnsureUnauthenticatedOptions = {},
): Promise<void> {
  const { auth, undecided } = await readAuth(options);
  const decision = decideEnsureUnauthenticated(
    { auth, undecided, url: await requestUrl() },
    {
      redirectTo: options.redirectTo,
      basePath: options.basePath ?? (await requestBasePath()),
      pageUrl: options.pageUrl,
    },
  );
  if (decision.action === "redirect") {
    const { redirect } = await import("next/navigation");
    redirect(decision.to);
  }
}

/**
 * Reads the URL of the visited page that the middleware hands to the render.
 *
 * @returns The visited URL.
 * @throws {ZitadelRuntimeError} `E_ZITADEL_ENSURE_REQUEST_URL_MISSING` when the middleware did not run on this route.
 */
async function requestUrl(): Promise<string> {
  const visitedUrl = (await headers()).get("x-zitadel-request-url");
  if (visitedUrl === null) {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_ENSURE_REQUEST_URL_MISSING",
      "ensureAuthenticated() and ensureUnauthenticated() found no request URL, because the middleware did not run on this route. Add the route to the middleware matcher.",
    );
  }
  return visitedUrl;
}

/**
 * Reads the base path of the app that the middleware hands to the render.
 *
 * @returns The base path, or `undefined` when the middleware did not run on this route, so the default applies.
 */
async function requestBasePath(): Promise<string | undefined> {
  const encoded = (await headers()).get("x-zitadel-ensure-base-path");
  return encoded === null ? undefined : decodeURI(encoded);
}

/**
 * Reads the login path of the middleware that the middleware hands to the render.
 *
 * @returns The login path of the middleware, or `undefined` when the middleware did not run on this route, so the default applies.
 */
async function requestLoginPath(): Promise<string | undefined> {
  const encoded = (await headers()).get("x-zitadel-ensure-login-path");
  return encoded === null ? undefined : decodeURI(encoded);
}

/**
 * Resolves the backend and the project that {@link getAuth} judges a session by.
 *
 * The project is `options.projectId`, else `ZITADEL_PROJECT_ID`, else
 * `NEXT_PUBLIC_ZITADEL_PROJECT_ID`, else the project of `configureZitadel()` when it has run in this
 * server runtime. The backend URL is `options.url`, else `ZITADEL_URL`, else
 * `http://localhost:8080`, and an empty value counts as unset. `getMe` reads the signed-in user's
 * data from the same backend and project.
 *
 * @param options - The verification settings that `getAuth` was given.
 * @returns The backend URL and the project, which is `undefined` when none is configured.
 */
export function authConnection(options: ZitadelAuthOptions): ZitadelServerConnection {
  const projectId =
    options.projectId ??
    (process.env.ZITADEL_PROJECT_ID ||
      process.env.NEXT_PUBLIC_ZITADEL_PROJECT_ID ||
      getZitadelConfig()?.projectId);
  const url = options.url || process.env.ZITADEL_URL || "http://localhost:8080";
  return { url, projectId };
}

let warnedMissingProject = false;

/**
 * Warns once per process that no project id is configured, which is why {@link getAuth} signs no
 * one in. Logging once keeps a misconfigured app from flooding its server log on every render.
 */
function warnMissingProject(): void {
  if (warnedMissingProject) {
    return;
  }
  warnedMissingProject = true;
  console.warn(
    "[zitadel] getAuth(): no project id is configured, so no session counts as signed in. " +
      "Set ZITADEL_PROJECT_ID, or pass the middleware's `projectId` to getAuth() (with " +
      "createProxy(config), that is config.projectId).",
  );
}
