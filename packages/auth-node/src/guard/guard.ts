import { isLoopback, type ZitadelRole, type ZitadelScope } from "../identifier/identifier.ts";
import type { ZitadelPermissions } from "../permission/permission.ts";
import { ZitadelAttributes } from "../telemetry/telemetry.ts";
import { observe, publishLog } from "../telemetry/channel.ts";
import { ZitadelAccessToken } from "../credential/credential.ts";
import type { ZitadelPrincipal } from "../dialect/dialect.ts";
import {
  ZitadelAuthError,
  type ZitadelChallenge,
  type ZitadelErrorCode,
  ZitadelProblem,
} from "../failure/failure.ts";
import type {
  ZitadelOpenedSession,
  ZitadelSessions,
  ZitadelUserSession,
} from "../session/session.ts";
import { withCookies } from "../session/sources.ts";
import { carriesToken } from "../proof/dpop.ts";

/**
 * Continue, with the caller.
 */
export interface ZitadelProceed {
  readonly kind: "proceed";
  readonly principal?: ZitadelPrincipal | undefined;
  readonly session?: ZitadelUserSession | undefined;
  /**
   * Added to the answer of the handler, such as a new `DPoP-Nonce`.
   */
  readonly headers?: Headers | undefined;
}

/**
 * Stop, with a status.
 */
export interface ZitadelRefuse {
  readonly kind: "refuse";
  readonly status: 400 | 401 | 403 | 429 | 500 | 502 | 503;
  readonly code: ZitadelErrorCode;
  readonly headers: Headers;
  readonly problem?: ZitadelProblem | undefined;
  readonly cause?: unknown;
}

export type ZitadelGuardResult =
  | ZitadelProceed
  | { readonly kind: "redirect"; readonly location: string; readonly cookies: readonly string[] }
  | ZitadelRefuse;

/**
 * What a handler behind a guard receives.
 */
export interface ZitadelGuardContext {
  readonly principal?: ZitadelPrincipal | undefined;
  readonly session?: ZitadelUserSession | undefined;
  readonly signal: AbortSignal;
}

/**
 * One method that returns proceed, redirect or refuse.
 */
export interface ZitadelGuard {
  /**
   * The largest request body that the guard reads.
   */
  readonly bodyLimit?: number | undefined;

  decide(
    request: Request,
    context?: {
      readonly principal?: ZitadelPrincipal | undefined;
      readonly session?: ZitadelUserSession | undefined;
      readonly signal?: AbortSignal | undefined;
    },
  ): Promise<ZitadelGuardResult>;
}

/**
 * A refusal from a status and a code, with the status that the code implies.
 *
 * @example
 * ```ts
 * return refuse(403, "permission_missing");
 * ```
 */
export function refuse(
  status: ZitadelRefuse["status"],
  code: ZitadelErrorCode,
  options: {
    /**
     * Several challenges make several `WWW-Authenticate` headers.
     */
    readonly challenge?: ZitadelChallenge | readonly ZitadelChallenge[] | undefined;
    readonly headers?: HeadersInit | undefined;
    readonly problemDetails?: boolean | undefined;
    readonly cause?: unknown;
  } = {},
): ZitadelRefuse {
  const headers = new Headers(options.headers);
  for (const challenge of options.challenge === undefined ? [] : [options.challenge].flat()) {
    headers.append("www-authenticate", challenge.toString());
  }
  return {
    kind: "refuse",
    status,
    code,
    headers,
    ...(options.problemDetails && { problem: new ZitadelProblem({ title: code, status }) }),
    ...(options.cause !== undefined && { cause: options.cause }),
  };
}

/**
 * The refusal for a failure of the library. Anything else is thrown again.
 *
 * @example
 * ```ts
 * const refused = refusal(error);
 * ```
 */
export function refusal(error: unknown, problemDetails = false): ZitadelRefuse {
  if (!ZitadelAuthError.is(error)) {
    throw error;
  }
  if (error.temporary) {
    return refuse(error.httpStatus === 429 ? 429 : 503, error.code, {
      headers: { "retry-after": "5" },
      problemDetails,
      cause: error,
    });
  }
  const status = error.httpStatus;
  return refuse(status, error.code, { problemDetails, cause: error });
}

/**
 * Whether the deciders allow the principal every subject, a role or a scope. Each
 * subject goes to the decider of its kind, the custom one when it answers that kind,
 * else the built-in one. A decider that refuses, or fails in a way that is not
 * temporary, denies. A temporary failure is thrown, to be answered with {@link refusal}.
 *
 * @example
 * ```ts
 * const allowed = await allows(auth.permissions, principal, [ZitadelRole.from("admin")]);
 * ```
 */
export async function allows(
  permissions: ZitadelPermissions,
  principal: ZitadelPrincipal,
  subjects: readonly (ZitadelRole | ZitadelScope)[],
): Promise<boolean> {
  if (subjects.length === 0) {
    return true;
  }
  try {
    const answers = await permissions.decide(subjects.map((subject) => ({ principal, subject })));
    return answers.length === subjects.length && answers.every((answer) => answer.allowed === true);
  } catch (error) {
    if (ZitadelAuthError.is(error) && error.temporary) {
      throw error;
    }
    return false;
  }
}

const opened = new WeakMap<Request, Map<ZitadelSessions, ZitadelOpenedSession>>();

// A hosted session that could not be checked is asked for once per request.
const undecided = new WeakMap<Request, Map<ZitadelSessions, unknown>>();

/**
 * Loads the session of a request once for each `sessions`. The cookies that a renewal produced are
 * written by {@link wrap} or the session middleware.
 *
 * @example
 * ```ts
 * const { session } = await openSession(auth.sessions, request);
 * ```
 */
export async function openSession(
  sessions: ZitadelSessions,
  request: Request,
): Promise<ZitadelOpenedSession> {
  if (carriesToken(request)) {
    return { session: undefined, cookies: [] };
  }
  let found = opened.get(request)?.get(sessions);
  if (found === undefined) {
    if (undecided.get(request)?.has(sessions) === true) {
      throw undecided.get(request)?.get(sessions);
    }
    try {
      found = await sessions.open(request, { signal: request.signal });
    } catch (error) {
      if (sessions.hosted !== undefined && ZitadelAuthError.is(error, "server_unavailable")) {
        undecided.set(request, (undecided.get(request) ?? new Map()).set(sessions, error));
      }
      throw error;
    }
    opened.set(request, (opened.get(request) ?? new Map()).set(sessions, found));
  }
  return found;
}

/**
 * The session cookies that the response to this request must set.
 *
 * @example
 * ```ts
 * const cookies = sessionCookies(request);
 * ```
 */
export function sessionCookies(request: Request): readonly string[] {
  return secured(
    request,
    [...(opened.get(request)?.values() ?? [])].flatMap((one) => one.cookies),
  );
}

function cookieNameOf(cookie: string): string {
  return cookie.split("=", 1)[0]?.trim() ?? "";
}

/**
 * The cookies that a response may set: a cookie only travels over https, except to the own machine.
 *
 * @internal
 */
export function secured(request: Request, cookies: readonly string[]): readonly string[] {
  if (isLoopback(new URL(request.url).hostname)) {
    return cookies;
  }
  return cookies.map((cookie) =>
    cookie.split(";").some((part) => part.trim().toLowerCase() === "secure")
      ? cookie
      : `${cookie}; Secure`,
  );
}

/**
 * The response with the cookies of a session, which no cache may keep. A cookie
 * that the response already sets keeps the value of the response.
 *
 * @example
 * ```ts
 * return withSessionCookies(response, sessionCookies(request));
 * ```
 */
export function withSessionCookies(response: Response, cookies: readonly string[]): Response {
  if (cookies.length === 0) {
    return response;
  }
  // A cookie that the handler wrote wins by name, such as after a logout.
  const set = new Set(response.headers.getSetCookie().map(cookieNameOf));
  const added = withCookies(
    response,
    cookies.filter((one) => !set.has(cookieNameOf(one))),
  );
  const headers = new Headers(added.headers);
  headers.set("cache-control", "private, no-store");
  return new Response(added.body, {
    status: added.status,
    statusText: added.statusText,
    headers,
  });
}

// A copy, because the headers of a response of fetch cannot be changed.
function withHeaders(response: Response, added: Headers | undefined): Response {
  if (added === undefined || [...added.keys()].length === 0) {
    return response;
  }
  const headers = new Headers(response.headers);
  added.forEach((value, name) => void headers.append(name, value));
  return new Response(response.body, {
    status: response.status,
    statusText: response.statusText,
    headers,
  });
}

// "login" for a ZitadelLoginGuard, and "resource" for the guard of an API.
function guardName(guard: ZitadelGuard): string {
  const { name } = guard as { readonly name?: string };
  return name ?? guard.constructor.name.replace(/^Zitadel|Guards?$/g, "").toLowerCase();
}

// The caller that a request was first approved for. A session without a
// principal names it until a principal does.
interface Caller {
  readonly principal: ZitadelPrincipal | undefined;
  readonly session: ZitadelUserSession | undefined;
}

const approved = new WeakMap<Request, Caller>();

// Every field that a check of a caller reads.
function described(principal: ZitadelPrincipal): string {
  const { kind, id, team, clientId, scopes, acr, amr, authTime, actor, claims } = principal;
  const roles = principal.roles().filter((role) => principal.holds(role));
  return JSON.stringify([
    ...[kind, id, team, clientId, acr, amr, authTime, actor, claims],
    scopes.map(String),
    roles.map(String),
  ]);
}

/**
 * Whether every check of one caller gives the same answer for the other.
 *
 * @internal
 */
export function sameCaller(one: ZitadelPrincipal, other: ZitadelPrincipal): boolean {
  return one === other || described(one) === described(other);
}

/**
 * Keeps the approved caller of a request on a second object for the same request.
 *
 * @internal
 */
export function keepCaller(from: Request, to: Request): void {
  const caller = approved.get(from);
  if (caller !== undefined) {
    approved.set(to, caller);
  }
}

/**
 * The caller that a guard approved for the request before, if there is one.
 *
 * @internal
 */
export function approvedPrincipal(request: Request): ZitadelPrincipal | undefined {
  return approved.get(request)?.principal;
}

function sameUser(one: Caller, other: Caller): boolean {
  if (one.principal !== undefined && other.principal !== undefined) {
    return sameCaller(one.principal, other.principal);
  }
  const id = (caller: Caller) => String(caller.principal?.id ?? caller.session?.userId);
  const issuer = (caller: Caller) => (caller.principal ?? caller.session)?.claims.iss;
  return id(one) === id(other) && (issuer(one) ?? issuer(other)) === (issuer(other) ?? issuer(one));
}

/**
 * The caller that a guard or the session middleware approved for the request
 * before, or `undefined`. A session read later keeps this caller.
 *
 * @internal
 */
export function approvedCaller(request: Request): ZitadelPrincipal | undefined {
  return approved.get(request)?.principal;
}

/**
 * Whether the request is a page load of a browser: a GET or HEAD that carries no
 * Authorization header and accepts `text/html`. Only such a request is redirected to
 * the login page; any other request without a session is refused with 401.
 *
 * @example
 * ```ts
 * const page = browserPage(
 *   new Request("https://app.example.com/", { headers: { accept: "text/html" } }),
 * );
 * ```
 *
 * @internal
 */
export function browserPage(request: Request): boolean {
  if (request.method !== "GET" && request.method !== "HEAD") {
    return false;
  }
  if (request.headers.has("authorization")) {
    return false;
  }
  return (request.headers.get("accept") ?? "")
    .split(",")
    .some((part) => part.split(";")[0]?.trim().toLowerCase() === "text/html");
}

/**
 * Approves the caller that a guard or the session middleware found. It is
 * `false` for another caller than the request already has.
 *
 * @internal
 */
export function claimCaller(
  request: Request,
  principal: ZitadelPrincipal | undefined,
  session: ZitadelUserSession | undefined,
): boolean {
  if (principal === undefined && session === undefined) {
    return true;
  }
  const found = { principal, session };
  const earlier = approved.get(request);
  if (earlier !== undefined && !sameUser(earlier, found)) {
    return false;
  }
  if (earlier?.principal === undefined) {
    approved.set(request, found);
  }
  return true;
}

// Guards that run after each other are one chain, so they approve one caller.
function chained(request: Request, result: ZitadelGuardResult): ZitadelGuardResult {
  if (result.kind !== "proceed" || claimCaller(request, result.principal, result.session)) {
    return result;
  }
  return refuse(403, "permission_missing");
}

/**
 * Turns a guard into a handler. It is the only place that writes a guard result.
 *
 * @example
 * ```ts
 * const orders = wrap(auth.guards.login(), async (_request, { session }) => new Response(session?.userId));
 * ```
 */
export function wrap<A extends unknown[]>(
  guard: ZitadelGuard,
  handler: (request: Request, context: ZitadelGuardContext, ...rest: A) => Promise<Response>,
): (request: Request, ...rest: A) => Promise<Response> {
  return async (request, ...rest) => {
    const result = await observe(ZitadelAttributes.spanGuardDecide, {}, async (attributes) => {
      const decided = chained(request, await guard.decide(request, { signal: request.signal }));
      attributes[ZitadelAttributes.guardName] = guardName(guard);
      attributes[ZitadelAttributes.guardResult] = decided.kind;
      if (decided.kind === "refuse") {
        attributes[ZitadelAttributes.errorCode] = decided.code;
      }
      return decided;
    });
    if (result.kind === "redirect") {
      const headers = { location: result.location, "cache-control": "no-store" };
      const response = new Response(null, { status: 302, headers });
      const cookies = [...sessionCookies(request), ...secured(request, result.cookies)];
      return withSessionCookies(response, cookies);
    }
    if (result.kind === "refuse") {
      publishLog("info", result.code);
      const status = result.status < 400 ? 500 : result.status;
      const response =
        result.problem?.toResponse(result.headers) ??
        new Response(null, { status, headers: result.headers });
      return withSessionCookies(response, sessionCookies(request));
    }
    // Only a proceed runs the handler, whatever an own guard returns.
    if (result.kind !== "proceed") {
      return new Response(null, { status: 500 });
    }
    const context = {
      principal: result.principal,
      session: result.session,
      signal: request.signal,
    };
    const answer = withHeaders(await handler(request, context, ...rest), result.headers);
    return withSessionCookies(answer, sessionCookies(request));
  };
}

/**
 * The refusal of a write that a browser sends for another origin. A browser adds
 * the cookie of a session by itself, so the cookie alone does not show that the
 * application asked. `GET`, `HEAD` and `OPTIONS` pass, and so does a client
 * that is no browser.
 *
 * @internal
 */
export function crossSite(
  request: Request,
  sessions: ZitadelSessions,
  problemDetails = false,
): ZitadelRefuse | undefined {
  if (["GET", "HEAD", "OPTIONS"].includes(request.method)) {
    return undefined;
  }
  const site = request.headers.get("sec-fetch-site");
  const origin = request.headers.get("origin");
  const host = sessions.hosted?.origin(request).host ?? new URL(request.url).host;
  const own =
    site !== null
      ? site === "same-origin" || site === "none"
      : origin === null || URL.parse(origin)?.host === host;
  return own ? undefined : refuse(403, "permission_missing", { problemDetails });
}

/**
 * The one bearer token of the `Authorization` header, if there is one.
 *
 * @throws ZitadelAuthError `token_invalid` if the request is ambiguous: a
 * malformed or second bearer value, or a token in the query (RFC 6750).
 *
 * @example
 * ```ts
 * const token = bearerToken(request);
 * ```
 */
export function bearerToken(request: Request): ZitadelAccessToken | undefined {
  const header = request.headers.get("authorization");
  const bearer = header !== null && /^Bearer( |$)/i.test(header);
  const found = bearer ? /^Bearer +([A-Za-z0-9._~+/=-]+)$/i.exec(header) : null;
  if (new URL(request.url).searchParams.has("access_token") || (bearer && found === null)) {
    throw new ZitadelAuthError("token_invalid", {}, { serverError: "invalid_request" });
  }
  return found?.[1] === undefined ? undefined : ZitadelAccessToken.from(found[1]);
}
