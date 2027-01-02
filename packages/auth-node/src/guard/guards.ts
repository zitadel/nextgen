import { checkSignInOptions, parseLocalPath, type ZitadelSignInOptions } from "../config/config.ts";
import { type ZitadelAssurance, checkAssurance, meetsAssurance } from "../authorize/authorize.ts";
import { ZitadelAccessToken } from "../credential/credential.ts";
import {
  checkExpectation,
  type ZitadelDialect,
  type ZitadelExpectation,
  type ZitadelPrincipal,
  ZitadelPrincipalKind,
  type ZitadelTokenVerifier,
} from "../dialect/dialect.ts";
import { ZitadelAuthError, ZitadelChallenge } from "../failure/failure.ts";
import {
  type ZitadelResourceUrl,
  type ZitadelRole,
  type ZitadelScope,
  type ZitadelTeamId,
  type ZitadelUserId,
  isLoopback,
} from "../identifier/identifier.ts";
import type { ZitadelLogin } from "../login/login.ts";
import { loginPageUrl, pendingSignIn } from "../login/redirect.ts";
import type {
  ZitadelAction,
  ZitadelObjectRef,
  ZitadelPermissions,
  ZitadelSubject,
} from "../permission/permission.ts";
import type { ZitadelClock } from "../port/port.ts";
import type { ZitadelSessions, ZitadelUserSession } from "../session/session.ts";
import { bindingChallenges, checkBinding, readToken, type SentToken } from "../proof/dpop.ts";
import type { ZitadelProofChecker } from "../proof/signature.ts";
import {
  browserPage,
  crossSite,
  openSession,
  refusal,
  refuse,
  sameCaller,
  secured,
  type ZitadelGuard,
  type ZitadelGuardResult,
  type ZitadelProceed,
  type ZitadelRefuse,
} from "./guard.ts";

// What the earlier guards of one ZitadelAllGuards found.
interface Checked {
  readonly principal: ZitadelPrincipal;
  readonly session: ZitadelUserSession | undefined;
  /**
   * The instance whose guard found the caller. Only its guards reuse the caller.
   */
  readonly owner: object | undefined;
  /**
   * The guards that authenticated and passed, each with what it found.
   */
  readonly passed: ReadonlyMap<ZitadelGuard, ZitadelProceed>;
}

// Only ZitadelAllGuards sets an entry, on the context object that it creates, so
// a principal that a middleware put into a context never replaces a guard.
const checks = new WeakMap<object, Checked>();

// The inner guard of each guard that only checks the caller.
const inners = new WeakMap<ZitadelGuard, ZitadelGuard>();

// The guard that finds the caller for this one.
function authenticating(guard: ZitadelGuard): ZitadelGuard {
  const inner = inners.get(guard);
  return inner === undefined ? guard : authenticating(inner);
}

// The guards of each instance share its parts, so the parts name the instance.
const owners = new WeakMap<ZitadelGuard, ZitadelGuardParts>();

function ownerOf(guard: ZitadelGuard): ZitadelGuardParts | undefined {
  return owners.get(authenticating(guard));
}

/**
 * Makes a guard one of the instance with these parts, so that it shares its caller.
 *
 * @internal
 */
export function ownGuard(guard: ZitadelGuard, parts: ZitadelGuardParts): void {
  owners.set(guard, parts);
}

// The instance whose guard found a caller, where the guard alone does not say it.
const finders = new WeakMap<ZitadelPrincipal, ZitadelGuardParts>();

/** @internal */
export function finderOf(
  guard: ZitadelGuard,
  principal: ZitadelPrincipal,
): ZitadelGuardParts | undefined {
  return finders.get(principal) ?? ownerOf(guard);
}

// A guard that found another caller than the chain returns refuses the chain.
async function onCaller(
  principal: ZitadelPrincipal | undefined,
  decision: Promise<ZitadelGuardResult>,
): Promise<ZitadelGuardResult> {
  const result = await decision;
  const other =
    principal !== undefined &&
    result.kind === "proceed" &&
    result.principal !== undefined &&
    !sameCaller(principal, result.principal);
  return other ? refuse(403, "permission_missing") : result;
}

// The decision of the inner guard. Inside ZitadelAllGuards a guard that already
// passed does not run again, because a proof works once.
function current(
  first: ZitadelGuard,
  request: Request,
  context: Parameters<ZitadelGuard["decide"]>[1],
): Promise<ZitadelGuardResult> {
  const checked = context && checks.get(context);
  if (checked !== undefined) {
    const passed = checked.passed.get(first);
    if (passed !== undefined) {
      return Promise.resolve(passed);
    }
    const { principal, session } = checked;
    const sameInstance = checked.owner !== undefined && checked.owner === ownerOf(first);
    // A login guard only reads the session, which an earlier guard of the same instance did.
    // A service caller has no session, so it never passes a login guard this way.
    if (
      sameInstance &&
      first instanceof ZitadelLoginGuard &&
      principal.kind === ZitadelPrincipalKind.User
    ) {
      return Promise.resolve({ kind: "proceed", principal, session });
    }
    if (sameInstance && first instanceof ZitadelRejectGuard && first.repeats(session)) {
      return first.again(request, principal, session);
    }
  }
  return onCaller(checked?.principal, first.decide(request, context));
}

function challengeHeaders(headers: Headers): Headers {
  const out = new Headers(headers);
  for (const challenge of bindingChallenges({}, "", [])) {
    out.append("www-authenticate", challenge.toString());
  }
  return out;
}

function apiLogin(request: Request, result: ZitadelGuardResult): ZitadelGuardResult {
  if (result.kind === "redirect") {
    const headers = new Headers();
    for (const cookie of secured(request, result.cookies)) {
      headers.append("set-cookie", cookie);
    }
    return refuse(401, "login_required", { headers: challengeHeaders(headers) });
  }
  if (result.kind !== "refuse" || result.headers.has("www-authenticate")) {
    return result;
  }
  return { ...result, headers: challengeHeaders(result.headers) };
}

function browserOnly(request: Request, result: ZitadelGuardResult): ZitadelGuardResult {
  if (browserPage(request)) {
    return result;
  }
  const signedOut =
    result.kind === "redirect" ||
    (result.kind === "refuse" && result.status === 401 && result.code === "login_required");
  return signedOut ? apiLogin(request, result) : result;
}

/**
 * What the guards of web routes need.
 */
export interface ZitadelGuardParts {
  /**
   * Absent without web settings. Then only a bearer token names a caller.
   */
  readonly sessions?: ZitadelSessions | undefined;
  readonly dialect: ZitadelDialect;
  readonly login?: Pick<ZitadelLogin, "start"> | undefined;
  readonly verifier: ZitadelTokenVerifier;
  readonly permissions: ZitadelPermissions;
  readonly clock: ZitadelClock;
  readonly leewaySeconds: number;
  readonly mfaAcrValues: readonly string[];
  /**
   * The login page of the hosted mode. A user without a session goes there,
   * with `signIn` in the query.
   */
  readonly loginPath?: string | undefined;
  readonly signIn?: ZitadelSignInOptions | undefined;
}

// Two paths without their trailing slashes.
function samePath(one: string, other: string): boolean {
  return one.replace(/\/+$/, "") === other.replace(/\/+$/, "");
}

// Refuses an option that the guard would not read, so that it never looks as if
// it were checked.
function only(options: object, used: readonly string[]): void {
  for (const [field, value] of Object.entries(options)) {
    if (value !== undefined && !used.includes(field)) {
      throw new ZitadelAuthError("config_invalid", { field });
    }
  }
}

const rejectOptions = ["callers", "expectation", "proofs", "problemDetails"] as const;

// A guard that would redirect a page to itself.
function loop(field: string): ZitadelGuardResult {
  const cause = new ZitadelAuthError("config_invalid", { field });
  return refuse(500, "config_invalid", { cause });
}

/**
 * A browser page load without a session goes to the login page. Any other request without
 * a session gets 401 with a `WWW-Authenticate` challenge.
 *
 * @example
 * ```ts
 * const guard = auth.guards.login();
 * ```
 */
export class ZitadelLoginGuard implements ZitadelGuard {
  readonly #parts: ZitadelGuardParts;

  /**
   * `signIn` replaces the sign-in options of the settings in the hosted mode.
   *
   * @throws ZitadelAuthError `config_invalid` for `signIn` outside that mode
   */
  constructor(
    parts: ZitadelGuardParts,
    options: { readonly signIn?: ZitadelSignInOptions | undefined } = {},
  ) {
    owners.set(this, parts);
    // Only the login page of the hosted mode reads the sign-in options.
    only(options, parts.loginPath === undefined ? [] : ["signIn"]);
    this.#parts = options.signIn === undefined ? parts : { ...parts, signIn: options.signIn };
  }

  async decide(request: Request): Promise<ZitadelGuardResult> {
    try {
      const { sessions } = this.#parts;
      const session = sessions && (await openSession(sessions, request)).session;
      if (sessions === undefined || session === undefined) {
        return this.#login(request);
      }
      session.accessToken();
      return (
        crossSite(request, sessions) ?? {
          kind: "proceed",
          session,
          principal: session.principal(this.#parts.dialect),
        }
      );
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
    const { login, loginPath } = this.#parts;
    if (!browserPage(request)) {
      return browserOnly(request, refuse(401, "login_required"));
    }
    if (loginPath !== undefined) {
      return this.#page(request, loginPath);
    }
    if (login === undefined) {
      return refuse(401, "login_required");
    }
    const url = new URL(request.url);
    try {
      return await login.start(
        { returnTo: `${url.pathname}${url.search}` },
        { request, signal: request.signal },
      );
    } catch (error) {
      return refusal(error);
    }
  }

  // The login page of the hosted mode, which the application serves.
  #page(request: Request, loginPath: string): ZitadelGuardResult {
    const { signIn = {} } = this.#parts;
    try {
      checkSignInOptions(signIn);
    } catch (error) {
      return refuse(500, "config_invalid", { cause: error });
    }
    const url = new URL(request.url);
    const location = loginPageUrl(loginPath, url, signIn);
    // The login page itself is behind this guard.
    if (samePath(new URL(location, url).pathname, url.pathname)) {
      return loop("loginPath");
    }
    return { kind: "redirect", location, cookies: [] };
  }
}

/**
 * Keeps signed-in users away from a page for signed-out ones, such as the login
 * page. It passes a signed-in user whose query has work to finish, and a request
 * whose hosted session could not be checked.
 *
 * @example
 * ```ts
 * const guard = auth.guards.signedOut("/home");
 * ```
 */
export class ZitadelSignedOutGuard implements ZitadelGuard {
  readonly #parts: ZitadelGuardParts;
  readonly #redirectTo: string;

  /**
   * @param redirectTo - The path for signed-in users.
   * @throws ZitadelAuthError `config_invalid`
   */
  constructor(parts: ZitadelGuardParts, redirectTo = "/") {
    if (parseLocalPath(redirectTo) === undefined) {
      throw new ZitadelAuthError("config_invalid", { field: "redirectTo" });
    }
    if (parts.sessions === undefined) {
      throw new ZitadelAuthError("config_invalid", { field: "sessionSource" });
    }
    this.#parts = parts;
    this.#redirectTo = redirectTo;
  }

  async decide(request: Request): Promise<ZitadelGuardResult> {
    const sessions = this.#parts.sessions as ZitadelSessions;
    try {
      const { session } = await openSession(sessions, request);
      if (session === undefined) {
        return { kind: "proceed" };
      }
      session.accessToken();
      const url = new URL(request.url);
      if (pendingSignIn(url.searchParams)) {
        return { kind: "proceed", session, principal: session.principal(this.#parts.dialect) };
      }
      if (samePath(new URL(this.#redirectTo, url).pathname, url.pathname)) {
        return loop("redirectTo");
      }
      return { kind: "redirect", location: this.#redirectTo, cookies: [] };
    } catch (error) {
      const gone =
        ZitadelAuthError.is(error, "login_required") ||
        ZitadelAuthError.is(error, "renewal_refused") ||
        (sessions.hosted !== undefined && ZitadelAuthError.is(error, "server_unavailable"));
      return gone ? { kind: "proceed" } : refusal(error);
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
  /**
   * Checks proofs, such as DPoP, on the tokens. It needs the public address of
   * the API and an expectation. Check a proof only once: in a
   * {@link ZitadelAllGuards}, the guard with the proofs comes first.
   */
  readonly proofs?:
    | {
        readonly address: ZitadelResourceUrl;
        readonly checkers: readonly ZitadelProofChecker[];
      }
    | undefined;
  readonly problemDetails?: boolean | undefined;
}

// An https address, or one of the own machine.
function secureAddress(address: string): boolean {
  const url = URL.parse(address);
  return (
    url !== null &&
    (url.protocol === "https:" || (url.protocol === "http:" && isLoopback(url.hostname)))
  );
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
    owners.set(this, parts);
    only(options, rejectOptions);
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
    const { proofs } = options;
    if (
      proofs !== undefined &&
      (!secureAddress(proofs.address) ||
        options.expectation === undefined ||
        !proofs.checkers?.length ||
        proofs.checkers.some((checker) => !checker))
    ) {
      throw new ZitadelAuthError("config_invalid", { field: "proofs" });
    }
  }

  async decide(request: Request): Promise<ZitadelGuardResult> {
    const { problemDetails = false, expectation } = this.#options;
    if (expectation !== undefined) {
      const sent = readToken(request);
      if (sent.invalid) {
        return this.#invalid(sent);
      }
      if (sent.scheme !== "") {
        return this.#token(request, sent, expectation);
      }
    }
    try {
      const { sessions } = this.#parts;
      const session = sessions && (await openSession(sessions, request)).session;
      session?.accessToken();
      const principal = session?.principal(this.#parts.dialect);
      if (sessions === undefined || principal === undefined) {
        return this.#loginRequired();
      }
      return (
        crossSite(request, sessions, problemDetails) ??
        this.#pass({ kind: "proceed", principal, session })
      );
    } catch (error) {
      // The session ended, so the caller has to log in again.
      if (
        ZitadelAuthError.is(error, "renewal_refused") ||
        ZitadelAuthError.is(error, "login_required")
      ) {
        return this.#loginRequired();
      }
      return refusal(error, problemDetails);
    }
  }

  /**
   * Whether this guard can decide about a caller that an earlier guard of
   * {@link ZitadelAllGuards} checked. A guard with proofs checks them itself,
   * and a guard without sessions takes no caller of a session.
   *
   * @internal
   */
  repeats(session: ZitadelUserSession | undefined): boolean {
    return (
      this.#options.proofs === undefined &&
      (this.#parts.sessions !== undefined || session === undefined)
    );
  }

  /**
   * Applies the expectation and the callers of this guard to a checked caller.
   *
   * @internal
   */
  async again(
    request: Request,
    principal: ZitadelPrincipal,
    session: ZitadelUserSession | undefined,
  ): Promise<ZitadelGuardResult> {
    const { expectation } = this.#options;
    if (expectation !== undefined) {
      const sent = readToken(request);
      if (sent.invalid) {
        return this.#invalid(sent);
      }
      if (sent.scheme !== "") {
        const verified = await this.#verify(request, sent, expectation);
        if ("status" in verified) {
          return verified;
        }
      }
    }
    return this.#pass({ kind: "proceed", principal, session });
  }

  #invalid(sent: SentToken): ZitadelRefuse {
    return refuse(400, "token_invalid", {
      challenge: this.#challenges(sent.scheme, "invalid_request"),
      problemDetails: this.#options.problemDetails,
    });
  }

  async #verify(
    request: Request,
    sent: SentToken,
    expectation: ZitadelExpectation,
  ): Promise<ZitadelPrincipal | ZitadelRefuse> {
    const { problemDetails = false } = this.#options;
    try {
      const token = ZitadelAccessToken.from(sent.token as string);
      return await this.#parts.verifier.verify(token, expectation, { signal: request.signal });
    } catch (error) {
      const refused = refusal(error, problemDetails);
      return refused.status === 401
        ? refuse(401, refused.code, {
            challenge: this.#challenges(sent.scheme, "invalid_token"),
            problemDetails,
            cause: error,
          })
        : refused;
    }
  }

  async #token(
    request: Request,
    sent: SentToken,
    expectation: ZitadelExpectation,
  ): Promise<ZitadelGuardResult> {
    const { problemDetails = false, proofs } = this.#options;
    const principal = await this.#verify(request, sent, expectation);
    if ("status" in principal) {
      return principal;
    }
    const { headers, refusal: refused } = await checkBinding(
      request,
      proofs?.address,
      sent.scheme,
      principal.claims,
      proofs?.checkers ?? [],
    );
    if (refused !== undefined) {
      return refused.status !== 401
        ? refusal(refused.cause, problemDetails)
        : refuse(401, refused.code, {
            challenge: this.#challenges(sent.scheme, refused.name),
            headers,
            problemDetails,
            cause: refused.cause,
          });
    }
    return this.#pass({ kind: "proceed", principal, headers });
  }

  #challenges(scheme: string, error?: string): ZitadelChallenge[] {
    return bindingChallenges({ error }, scheme, this.#options.proofs?.checkers ?? []);
  }

  #loginRequired(): ZitadelGuardResult {
    return refuse(401, "login_required", {
      challenge: this.#challenges(""),
      problemDetails: this.#options.problemDetails,
    });
  }

  #pass(result: ZitadelProceed): ZitadelGuardResult {
    return this.#callers.includes((result.principal as ZitadelPrincipal).kind)
      ? result
      : refuse(403, "permission_missing", { problemDetails: this.#options.problemDetails });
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
    only(options, ["object", "team"]);
    if (!permissions.canAnswer(subject.kind)) {
      throw new ZitadelAuthError("config_invalid", { field: "decider" });
    }
    if (options.object !== undefined && subject.kind !== "action") {
      throw new ZitadelAuthError("config_invalid", { field: "object" });
    }
    if (options.team !== undefined && !permissions.readsTeam(subject.kind)) {
      throw new ZitadelAuthError("config_invalid", { field: "team" });
    }
    inners.set(this, first);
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
    const result = browserOnly(request, await current(this.#first, request, context));
    if (result.kind !== "proceed") {
      return result;
    }
    const { principal } = result;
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
      // A decider that cannot answer denies. Only an outage asks to try again.
      return ZitadelAuthError.is(error) && error.temporary
        ? refusal(error)
        : refuse(403, "permission_missing", { cause: error });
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
    inners.set(this, first);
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
      return browserOnly(request, result);
    }
    const { principal } = result;
    const { clock, leewaySeconds, mfaAcrValues, login } = this.#parts;
    const rules = { now: clock.now(), leewaySeconds, mfaAcrValues };
    if (principal !== undefined && meetsAssurance(this.#assurance, principal, rules)) {
      return result;
    }
    const { acr, mfa, maxAgeSeconds } = this.#assurance;
    // A browser with a session gets a new login, an API client gets the challenge.
    if (login !== undefined && browserPage(request) && result.session !== undefined) {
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
    only(options, ["allowed"]);
    inners.set(this, first);
    this.#first = first;
    this.#allowed = options.allowed ?? [];
  }

  async decide(
    request: Request,
    context?: Parameters<ZitadelGuard["decide"]>[1],
  ): Promise<ZitadelGuardResult> {
    const result = await current(this.#first, request, context);
    if (result.kind !== "proceed") {
      return browserOnly(request, result);
    }
    const { principal } = result;
    // Without a caller nothing shows that nobody acts for another person.
    const passes =
      principal !== undefined &&
      (principal.actor === undefined || this.#allowed.includes(principal.actor));
    return passes ? result : refuse(403, "permission_missing");
  }
}

/**
 * Every guard must proceed, in order, and all of them for one caller. A guard
 * that finds another caller than an earlier one refuses with 403.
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
    inners.set(this, guards[0] as ZitadelGuard);
    this.#guards = guards;
  }

  async decide(
    request: Request,
    context?: Parameters<ZitadelGuard["decide"]>[1],
  ): Promise<ZitadelGuardResult> {
    let checked = context && checks.get(context);
    // Only what the guards of this All found, never what a middleware put there.
    let principal: ZitadelPrincipal | undefined;
    let session: ZitadelUserSession | undefined;
    let owner = checked?.owner;
    const headers = new Headers();
    for (const guard of this.#guards) {
      const inner = {
        ...context,
        principal: checked ? checked.principal : context?.principal,
        session: checked ? checked.session : context?.session,
      };
      if (checked !== undefined) {
        checks.set(inner, checked);
      }
      const result = await onCaller(checked?.principal, guard.decide(request, inner));
      if (result.kind !== "proceed") {
        return result;
      }
      if (principal === undefined && result.principal !== undefined) {
        owner ??= finderOf(guard, result.principal);
      }
      principal ??= result.principal;
      session ??= result.session;
      const passed = new Map(checked?.passed);
      if (result.principal !== undefined) {
        // Without headers, which are added once.
        passed.set(authenticating(guard), {
          kind: "proceed",
          principal: result.principal,
          session: result.session,
        });
      }
      if (principal !== undefined) {
        checked = { principal, session, passed, owner };
      }
      result.headers?.forEach((value, name) => void headers.append(name, value));
    }
    if (principal !== undefined && owner !== undefined) {
      finders.set(principal, owner as ZitadelGuardParts);
    }
    return { kind: "proceed", principal, session, headers };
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

  /**
   * `signIn` replaces the sign-in options of the settings in the hosted mode.
   */
  login(options?: { readonly signIn?: ZitadelSignInOptions | undefined }): ZitadelGuard {
    return new ZitadelLoginGuard(this.#parts, options);
  }

  /**
   * Passes users without a session, and sends the others to `redirectTo`.
   */
  signedOut(redirectTo?: string): ZitadelGuard {
    return new ZitadelSignedOutGuard(this.#parts, redirectTo);
  }

  reject(options?: ZitadelRejectOptions): ZitadelGuard {
    return new ZitadelRejectGuard(this.#parts, options);
  }

  role(
    role: ZitadelRole,
    options: ZitadelRejectOptions & { readonly team?: ZitadelTeamId | undefined } = {},
  ): ZitadelGuard {
    only(options, [...rejectOptions, "team"]);
    return this.#permission(role, options);
  }

  scope(scope: ZitadelScope, options: ZitadelRejectOptions = {}): ZitadelGuard {
    only(options, rejectOptions);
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
    const api =
      options.callers !== undefined ||
      options.expectation !== undefined ||
      options.proofs !== undefined;
    const { object, team, ...rest } = options;
    // A login guard sends no problem details.
    if (!api) {
      only(rest, []);
    }
    const first = api ? this.reject(rest) : this.login();
    return new ZitadelPermissionGuard(first, this.#parts.permissions, subject, { object, team });
  }
}
