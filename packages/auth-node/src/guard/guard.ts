import { ZitadelAttributes } from "../telemetry/attributes.ts";
import { observe } from "../telemetry/channel.ts";
import { type ZitadelAssurance, checkAssurance, meetsAssurance } from "../authorize/authorize.ts";
import { ZitadelAccessToken } from "../credential/credential.ts";
import {
  checkExpectation,
  type ZitadelDialect,
  type ZitadelExpectation,
  type ZitadelPrincipal,
  type ZitadelPrincipalKind,
  type ZitadelTokenVerifier,
} from "../dialect/dialect.ts";
import {
  ZitadelAuthError,
  ZitadelChallenge,
  type ZitadelErrorCode,
  ZitadelProblem,
} from "../failure/failure.ts";
import type {
  ZitadelRole,
  ZitadelScope,
  ZitadelTeamId,
  ZitadelUserId,
} from "../identifier/identifiers.ts";
import type { ZitadelLogin } from "../login/login.ts";
import type {
  ZitadelAction,
  ZitadelObjectRef,
  ZitadelPermissions,
  ZitadelSubject,
} from "../permission/permission.ts";
import type { ZitadelClock } from "../port/port.ts";
import {
  withCookies,
  type ZitadelOpenedSession,
  type ZitadelSessions,
  type ZitadelUserSession,
} from "../session/session.ts";

/**
 * Continue, with the caller.
 */
export interface ZitadelProceed {
  readonly kind: "proceed";
  readonly principal?: ZitadelPrincipal | undefined;
  readonly session?: ZitadelUserSession | undefined;
}

/**
 * Stop, with a status.
 */
export interface ZitadelRefuse {
  readonly kind: "refuse";
  readonly status: 400 | 401 | 403 | 500 | 502 | 503;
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
    readonly challenge?: ZitadelChallenge | undefined;
    readonly headers?: HeadersInit | undefined;
    readonly problemDetails?: boolean | undefined;
    readonly cause?: unknown;
  } = {},
): ZitadelRefuse {
  const headers = new Headers(options.headers);
  if (options.challenge !== undefined) {
    headers.set("www-authenticate", options.challenge.toString());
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
    return refuse(503, error.code, {
      headers: { "retry-after": "1" },
      problemDetails,
      cause: error,
    });
  }
  const status = error.httpStatus;
  return refuse(status, error.code, { problemDetails, cause: error });
}

const opened = new WeakMap<Request, ZitadelOpenedSession>();

/**
 * Loads the session of a request once. The cookies that a renewal produced are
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
  let found = opened.get(request);
  if (found === undefined) {
    found = await sessions.open(request, { signal: request.signal });
    opened.set(request, found);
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
  return opened.get(request)?.cookies ?? [];
}

// The caller that an outer guard passed, or the decision of the inner guard. So
// a guard inside ZitadelAllGuards checks the caller of the guard before it.
function current(
  first: ZitadelGuard,
  request: Request,
  context: Parameters<ZitadelGuard["decide"]>[1],
): Promise<ZitadelGuardResult> {
  const { principal, session } = context ?? {};
  return principal === undefined
    ? first.decide(request, context)
    : Promise.resolve({ kind: "proceed", principal, session });
}

// Only a page load can go to the login page and come back.
function isPageLoad(request: Request): boolean {
  return request.method === "GET" || request.method === "HEAD";
}

// "login" for a ZitadelLoginGuard, and "resource" for the guard of an API.
function guardName(guard: ZitadelGuard): string {
  const { name } = guard as { readonly name?: string };
  return name ?? guard.constructor.name.replace(/^Zitadel|Guards?$/g, "").toLowerCase();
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
      const decided = await guard.decide(request, { signal: request.signal });
      attributes[ZitadelAttributes.guardName] = guardName(guard);
      attributes[ZitadelAttributes.guardResult] = decided.kind;
      return decided;
    });
    if (result.kind === "redirect") {
      const response = new Response(null, { status: 302, headers: { location: result.location } });
      return withCookies(response, [...sessionCookies(request), ...result.cookies]);
    }
    if (result.kind === "refuse") {
      const response =
        result.problem?.toResponse(result.headers) ??
        new Response(null, { status: result.status, headers: result.headers });
      return withCookies(response, sessionCookies(request));
    }
    const context = {
      principal: result.principal,
      session: result.session,
      signal: request.signal,
    };
    return withCookies(await handler(request, context, ...rest), sessionCookies(request));
  };
}

/**
 * What the guards of web routes need.
 */
export interface ZitadelGuardParts {
  readonly sessions: ZitadelSessions;
  readonly dialect: ZitadelDialect;
  readonly login: Pick<ZitadelLogin, "start">;
  readonly verifier: ZitadelTokenVerifier;
  readonly permissions: ZitadelPermissions;
  readonly clock: ZitadelClock;
  readonly leewaySeconds: number;
  readonly mfaAcrValues: readonly string[];
}

/**
 * A user without a session goes to the login page.
 *
 * @example
 * ```ts
 * const guard = auth.guards.login();
 * ```
 */
export class ZitadelLoginGuard implements ZitadelGuard {
  readonly #parts: ZitadelGuardParts;

  constructor(parts: ZitadelGuardParts) {
    this.#parts = parts;
  }

  async decide(request: Request): Promise<ZitadelGuardResult> {
    try {
      const { session } = await openSession(this.#parts.sessions, request);
      if (session === undefined) {
        return this.#login(request);
      }
      session.accessToken();
      return { kind: "proceed", session, principal: session.principal(this.#parts.dialect) };
    } catch (error) {
      if (
        ZitadelAuthError.is(error, "login_required") ||
        ZitadelAuthError.is(error, "renewal_refused")
      ) {
        return this.#login(request);
      }
      return refusal(error);
    }
  }

  async #login(request: Request): Promise<ZitadelGuardResult> {
    if (!isPageLoad(request)) {
      return refuse(401, "login_required");
    }
    const url = new URL(request.url);
    try {
      return await this.#parts.login.start(
        { returnTo: `${url.pathname}${url.search}` },
        { request, signal: request.signal },
      );
    } catch (error) {
      return refusal(error);
    }
  }
}

/**
 * The callers that a guard accepts, and the expectation of service tokens.
 */
export interface ZitadelRejectOptions {
  /**
   * Default: users only.
   */
  readonly callers?: readonly ZitadelPrincipalKind[] | undefined;
  /**
   * Required when `callers` includes `service`.
   */
  readonly expectation?: ZitadelExpectation | undefined;
  readonly problemDetails?: boolean | undefined;
}

/**
 * The one bearer token of the `Authorization` header, if there is one.
 *
 * @example
 * ```ts
 * const token = bearerToken(request);
 * ```
 */
export function bearerToken(request: Request): ZitadelAccessToken | undefined {
  const header = request.headers.get("authorization");
  const found = header === null ? null : /^Bearer +([A-Za-z0-9._~+/=-]+)$/i.exec(header);
  return found?.[1] === undefined ? undefined : ZitadelAccessToken.from(found[1]);
}

/**
 * Returns 401 in place of a redirect, for API routes.
 *
 * @example
 * ```ts
 * const guard = auth.guards.reject();
 * ```
 */
export class ZitadelRejectGuard implements ZitadelGuard {
  readonly #parts: ZitadelGuardParts;
  readonly #callers: readonly ZitadelPrincipalKind[];
  readonly #options: ZitadelRejectOptions;

  constructor(parts: ZitadelGuardParts, options: ZitadelRejectOptions = {}) {
    this.#parts = parts;
    this.#options = options;
    this.#callers = options.callers ?? ["user"];
    if (this.#callers.length === 0) {
      throw new ZitadelAuthError("config_invalid", { field: "callers" });
    }
    if (options.expectation !== undefined) {
      checkExpectation(options.expectation);
    } else if (this.#callers.includes("service")) {
      throw new ZitadelAuthError("config_invalid", { field: "expectation" });
    }
  }

  async decide(request: Request): Promise<ZitadelGuardResult> {
    const { problemDetails = false, expectation } = this.#options;
    try {
      let principal: ZitadelPrincipal | undefined;
      let session: ZitadelUserSession | undefined;
      const token = bearerToken(request);
      if (token !== undefined && expectation !== undefined) {
        principal = await this.#parts.verifier.verify(token, expectation, {
          signal: request.signal,
        });
      } else {
        session = (await openSession(this.#parts.sessions, request)).session;
        session?.accessToken();
        principal = session?.principal(this.#parts.dialect);
      }
      if (principal === undefined) {
        return refuse(401, "login_required", {
          challenge: new ZitadelChallenge(),
          problemDetails,
        });
      }
      if (!this.#callers.includes(principal.kind)) {
        return refuse(403, "permission_missing", { problemDetails });
      }
      return { kind: "proceed", principal, session };
    } catch (error) {
      // The session ended, so the caller has to log in again.
      if (
        ZitadelAuthError.is(error, "renewal_refused") ||
        ZitadelAuthError.is(error, "login_required")
      ) {
        return refuse(401, "login_required", {
          challenge: new ZitadelChallenge(),
          problemDetails,
        });
      }
      const refused = refusal(error, problemDetails);
      if (refused.status === 401 && bearerToken(request) !== undefined) {
        refused.headers.set(
          "www-authenticate",
          new ZitadelChallenge({ error: "invalid_token" }).toString(),
        );
      }
      return refused;
    }
  }
}

/**
 * Proceeds only for a caller that holds a role, a scope or an action.
 *
 * @example
 * ```ts
 * const guard = auth.guards.role(role);
 * ```
 */
export class ZitadelPermissionGuard implements ZitadelGuard {
  readonly #first: ZitadelGuard;
  readonly #permissions: ZitadelPermissions;
  readonly #subject: ZitadelSubject;
  readonly #object: ZitadelObjectRef | undefined;
  readonly #team: ZitadelTeamId | undefined;

  constructor(
    first: ZitadelGuard,
    permissions: ZitadelPermissions,
    subject: ZitadelSubject,
    options: {
      readonly object?: ZitadelObjectRef | undefined;
      readonly team?: ZitadelTeamId | undefined;
    } = {},
  ) {
    if (
      !permissions.canAnswer(subject.kind) ||
      (options.object !== undefined && subject.kind !== "action")
    ) {
      throw new ZitadelAuthError("config_invalid", { field: "decider" });
    }
    this.#first = first;
    this.#permissions = permissions;
    this.#subject = subject;
    this.#object = options.object;
    this.#team = options.team;
  }

  async decide(
    request: Request,
    context?: Parameters<ZitadelGuard["decide"]>[1],
  ): Promise<ZitadelGuardResult> {
    const result = await current(this.#first, request, context);
    if (result.kind !== "proceed") {
      return result;
    }
    const principal = result.principal ?? context?.principal;
    if (principal === undefined) {
      return refuse(403, "permission_missing");
    }
    try {
      const [answer] = await this.#permissions.decide(
        [{ principal, subject: this.#subject, object: this.#object, team: this.#team }],
        { signal: request.signal },
      );
      return answer?.allowed ? result : refuse(403, "permission_missing");
    } catch (error) {
      return refusal(error);
    }
  }
}

/**
 * Asks for a recent or stronger login, RFC 9470.
 *
 * @example
 * ```ts
 * const guard = auth.guards.stepUp({ mfa: true });
 * ```
 */
export class ZitadelAssuranceGuard implements ZitadelGuard {
  readonly #first: ZitadelGuard;
  readonly #parts: ZitadelGuardParts;
  readonly #assurance: ZitadelAssurance;

  constructor(first: ZitadelGuard, parts: ZitadelGuardParts, assurance: ZitadelAssurance) {
    checkAssurance(assurance);
    this.#first = first;
    this.#parts = parts;
    this.#assurance = assurance;
  }

  async decide(
    request: Request,
    context?: Parameters<ZitadelGuard["decide"]>[1],
  ): Promise<ZitadelGuardResult> {
    const result = await current(this.#first, request, context);
    if (result.kind !== "proceed") {
      return result;
    }
    const principal = result.principal ?? context?.principal;
    const { clock, leewaySeconds, mfaAcrValues, login } = this.#parts;
    const rules = { now: clock.now(), leewaySeconds, mfaAcrValues };
    if (principal !== undefined && meetsAssurance(this.#assurance, principal, rules)) {
      return result;
    }
    const { acr, mfa, maxAgeSeconds } = this.#assurance;
    // A browser with a session gets a new login, an API client gets the challenge.
    if (
      isPageLoad(request) &&
      (result.session ?? context?.session) !== undefined &&
      request.headers.get("authorization") === null
    ) {
      const url = new URL(request.url);
      try {
        return await login.start(
          { returnTo: `${url.pathname}${url.search}`, assurance: this.#assurance },
          { request, signal: request.signal },
        );
      } catch (error) {
        return refusal(error);
      }
    }
    const values = acr?.length ? acr : mfa ? mfaAcrValues : [];
    return refuse(401, "assurance_required", {
      challenge: new ZitadelChallenge({
        error: "insufficient_user_authentication",
        acrValues: values,
        maxAgeSeconds,
      }),
    });
  }
}

/**
 * Refuses a caller that acts for another person, unless that person is allowed to.
 *
 * @example
 * ```ts
 * const guard = auth.guards.actor();
 * ```
 */
export class ZitadelActorGuard implements ZitadelGuard {
  readonly #first: ZitadelGuard;
  readonly #allowed: readonly ZitadelUserId[];

  constructor(
    first: ZitadelGuard,
    options: { readonly allowed?: readonly ZitadelUserId[] | undefined } = {},
  ) {
    this.#first = first;
    this.#allowed = options.allowed ?? [];
  }

  async decide(
    request: Request,
    context?: Parameters<ZitadelGuard["decide"]>[1],
  ): Promise<ZitadelGuardResult> {
    const result = await current(this.#first, request, context);
    const actor =
      result.kind === "proceed" ? (result.principal ?? context?.principal)?.actor : undefined;
    return actor === undefined || this.#allowed.includes(actor)
      ? result
      : refuse(403, "permission_missing");
  }
}

/**
 * Every guard must proceed, in order.
 *
 * @example
 * ```ts
 * const guard = new ZitadelAllGuards(first, second);
 * ```
 */
export class ZitadelAllGuards implements ZitadelGuard {
  readonly #guards: readonly ZitadelGuard[];

  constructor(...guards: readonly ZitadelGuard[]) {
    if (guards.length === 0) {
      throw new ZitadelAuthError("config_invalid", { field: "guards" });
    }
    this.#guards = guards;
  }

  async decide(
    request: Request,
    context?: Parameters<ZitadelGuard["decide"]>[1],
  ): Promise<ZitadelGuardResult> {
    let principal = context?.principal;
    let session = context?.session;
    for (const guard of this.#guards) {
      const result = await guard.decide(request, { ...context, principal, session });
      if (result.kind !== "proceed") {
        return result;
      }
      principal = result.principal ?? principal;
      session = result.session ?? session;
    }
    return { kind: "proceed", principal, session };
  }
}

/**
 * The ready-made guards of `auth.guards`.
 *
 * @example
 * ```ts
 * const guard = auth.guards.login();
 * ```
 */
export class ZitadelGuards {
  readonly #parts: ZitadelGuardParts;

  constructor(parts: ZitadelGuardParts) {
    this.#parts = parts;
  }

  login(): ZitadelGuard {
    return new ZitadelLoginGuard(this.#parts);
  }

  reject(options?: ZitadelRejectOptions): ZitadelGuard {
    return new ZitadelRejectGuard(this.#parts, options);
  }

  role(
    role: ZitadelRole,
    options: ZitadelRejectOptions & { readonly team?: ZitadelTeamId | undefined } = {},
  ): ZitadelGuard {
    return this.#permission(role, options);
  }

  scope(scope: ZitadelScope, options: ZitadelRejectOptions = {}): ZitadelGuard {
    return this.#permission(scope, options);
  }

  permission(action: ZitadelAction, object?: ZitadelObjectRef): ZitadelGuard {
    return this.#permission(action, { object });
  }

  /**
   * Asks for a stronger or newer login. `first` finds the caller: the login
   * guard by default, or the guard of an API, which then answers with a challenge.
   */
  stepUp(assurance: ZitadelAssurance, first: ZitadelGuard = this.login()): ZitadelGuard {
    return new ZitadelAssuranceGuard(first, this.#parts, assurance);
  }

  actor(options?: { readonly allowed?: readonly ZitadelUserId[] | undefined }): ZitadelGuard {
    return new ZitadelActorGuard(this.login(), options);
  }

  #permission(
    subject: ZitadelSubject,
    options: ZitadelRejectOptions & {
      readonly object?: ZitadelObjectRef | undefined;
      readonly team?: ZitadelTeamId | undefined;
    },
  ): ZitadelGuard {
    // With `callers` or an expectation it is an API route, which is refused and never redirected.
    const api = options.callers !== undefined || options.expectation !== undefined;
    const first = api ? this.reject(options) : this.login();
    return new ZitadelPermissionGuard(first, this.#parts.permissions, subject, options);
  }
}
