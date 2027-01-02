import type { ZitadelClientId, ZitadelProjectId } from "../identifier/identifier.ts";
import { server } from "../telemetry/channel.ts";
import { ZitadelAttributes } from "../telemetry/telemetry.ts";
import { observe } from "../telemetry/channel.ts";
import {
  randomValue,
  ZitadelAssuranceStep,
  type ZitadelAuthorizeAnswer,
  type ZitadelAuthorizeRequest,
  type ZitadelAuthorizeStep,
  ZitadelIssuerStep,
  meetsAssurance,
  ZitadelPkceStep,
  ZitadelResourceStep,
  ZitadelStateStep,
} from "../authorize/authorize.ts";
import type { ZitadelAuthConfig } from "../config/config.ts";
import type { ZitadelDialect } from "../dialect/dialect.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import { warn } from "../auth.ts";
import {
  ZitadelResourceUrl,
  ZitadelScope,
  type ZitadelServerSessionId,
  type ZitadelSessionId,
  type ZitadelUserId,
} from "../identifier/identifier.ts";
import { base64Url, type ZitadelAlgorithm, ZitadelJwt } from "../jose/jose.ts";
import type { ZitadelKeySet } from "../jose/keyset.ts";
import { ZitadelCodeGrant, type ZitadelTokenClient, type ZitadelTokenSet } from "../grant/grant.ts";
import type { ZitadelServerMetadata } from "../metadata/metadata.ts";
import type { ZitadelCallOptions, ZitadelServices } from "../port/port.ts";
import { type ZitadelSessions, ZitadelUserSession } from "../session/session.ts";
import {
  attemptSeconds,
  type ZitadelAttemptCookie,
  type ZitadelLoginAttempt,
  type ZitadelLoginResult,
  type ZitadelLoginStartOptions,
  type ZitadelRedirect,
  ZitadelReturnTo,
} from "./redirect.ts";

// The projects of the resources that this login asks for.
function projectsOf(start: ZitadelLoginStartOptions): readonly ZitadelProjectId[] {
  const resources = start.resources ?? [];
  const projects = start.projects ?? new Map<ZitadelResourceUrl, ZitadelProjectId>();
  if ([...projects.keys()].some((resource) => !resources.includes(resource))) {
    throw new ZitadelAuthError("config_invalid", { field: "projects" });
  }
  return resources.flatMap((resource) => projects.get(resource) ?? []);
}

/**
 * An own step after each login. It returns the session, a changed copy, or
 * throws to refuse the login.
 */
export interface ZitadelLoginHook {
  afterLogin(
    session: ZitadelUserSession,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelUserSession>;
}

/**
 * The parts that a login needs.
 */
export interface ZitadelLoginParts {
  readonly config: ZitadelAuthConfig;
  readonly services: ZitadelServices;
  readonly dialect: ZitadelDialect;
  readonly tokenClient: ZitadelTokenClient;
  /**
   * Without sessions and attempts only a loopback login works.
   */
  readonly sessions?: ZitadelSessions | undefined;
  /** @internal */
  readonly attempts?: ZitadelAttemptCookie | undefined;
  readonly metadata: (options?: ZitadelCallOptions) => Promise<ZitadelServerMetadata>;
  readonly keys: (options?: ZitadelCallOptions) => Promise<Pick<ZitadelKeySet, "keys">>;
  readonly algorithms?: readonly ZitadelAlgorithm[] | undefined;
  readonly steps?: readonly ZitadelAuthorizeStep[] | undefined;
  readonly hooks?: readonly ZitadelLoginHook[] | undefined;
  readonly mfaAcrValues?: readonly string[] | undefined;
}

const reserved = [
  "state",
  "nonce",
  "code_challenge",
  "code_challenge_method",
  "client_id",
  "redirect_uri",
  "response_type",
  "scope",
  "request",
];

/**
 * Starts and finishes a login with the authorization code and PKCE.
 *
 * @example
 * ```ts
 * const redirect = await auth.login.start();
 * ```
 */
export class ZitadelLogin {
  readonly #parts: ZitadelLoginParts;

  constructor(parts: ZitadelLoginParts) {
    this.#parts = parts;
  }

  /**
   * The address of the login page and the attempt cookie.
   *
   * @param options.request the current request, to keep the attempts of other tabs.
   */
  async start(
    start: ZitadelLoginStartOptions = {},
    options: ZitadelCallOptions & { readonly request?: Request | undefined } = {},
  ): Promise<ZitadelRedirect> {
    const redirectUrl = this.#redirectUrl();
    const { attempts } = this.#web();
    const { location, attempt } = await observe(
      ZitadelAttributes.spanLoginStart,
      {
        [ZitadelAttributes.authorizeSteps]: [
          ...this.#steps(start),
          ...(this.#parts.steps ?? []),
        ].map((step) => step.constructor.name),
        ...server(this.#parts.config.issuer),
      },
      () => this.prepare(start, redirectUrl, options),
    );
    const previous = options.request === undefined ? [] : await attempts.read(options.request);
    return Object.freeze({
      kind: "redirect",
      location: location.href,
      cookies: Object.freeze([await attempts.write([...previous, attempt])]),
    });
  }

  /**
   * The address of one login and what must be kept until its answer. For a
   * login that keeps it itself, such as the loopback login.
   * @internal
   */
  async prepare(
    start: ZitadelLoginStartOptions,
    redirectUrl: string,
    options?: ZitadelCallOptions,
  ): Promise<{ readonly location: URL; readonly attempt: ZitadelLoginAttempt }> {
    const { config, services, dialect } = this.#parts;
    const metadata = await this.#parts.metadata(options);
    if (metadata.authorizationEndpoint === undefined) {
      throw new ZitadelAuthError("server_refused", {});
    }
    const scopes = [
      "openid",
      // The configured scopes replace the default, `offline_access`.
      ...(config.scopes?.length ? config.scopes : ["offline_access"]),
      ...(start.scopes ?? []),
      ...dialect.scopes(start.team, start.idpHint, projectsOf(start)),
    ];
    const params = new URLSearchParams({
      response_type: "code",
      client_id: config.clientId as ZitadelClientId,
      redirect_uri: redirectUrl,
      scope: [...new Set(scopes.map(String))].join(" "),
    });
    const extra = {
      login_hint: start.loginHint,
      ui_locales: start.uiLocales?.join(" "),
      prompt: start.prompt,
    };
    for (const [name, value] of Object.entries(extra)) {
      if (value) {
        params.set(name, value);
      }
    }
    let request: ZitadelAuthorizeRequest = { params };
    for (const step of this.#steps(start)) {
      request = await step.prepare(request, options);
    }
    // Every value of a name counts, so that an added second one is seen too.
    const protect = (): string =>
      JSON.stringify(reserved.map((name) => request.params.getAll(name)));
    const protectedValues = protect();
    for (const step of this.#parts.steps ?? []) {
      request = await step.prepare(request, options);
    }
    if (protect() !== protectedValues) {
      throw new ZitadelAuthError("config_invalid", { field: "authorizeSteps" });
    }
    const location = new URL(metadata.authorizationEndpoint);
    for (const [name, value] of request.params) {
      location.searchParams.append(name, value);
    }
    const attempt: ZitadelLoginAttempt = {
      state: request.state as string,
      nonce: request.nonce as string,
      verifier: request.verifier as string,
      return_to: ZitadelReturnTo.resolve(
        start.returnTo,
        redirectUrl,
        config.defaultReturnTo ?? "/",
      ),
      created_at: Math.floor(services.clock.now().getTime() / 1000),
      team: start.team,
      assurance: start.assurance,
      resources: start.resources,
      scopes: (location.searchParams.get("scope") ?? "").split(" "),
      projects: start.projects && Object.fromEntries(start.projects),
    };
    return { location, attempt };
  }

  /**
   * Checks the callback, exchanges the code and saves the new session.
   *
   * @throws ZitadelAuthError `callback_invalid`, `issuer_mismatch`,
   * `login_refused`, `server_refused` or `server_unavailable`.
   */
  finish(request: Request, options?: ZitadelCallOptions): Promise<ZitadelLoginResult> {
    return observe(ZitadelAttributes.spanLoginCallback, server(this.#parts.config.issuer), () =>
      this.#finish(request, options),
    );
  }

  async #finish(request: Request, options?: ZitadelCallOptions): Promise<ZitadelLoginResult> {
    const call = { signal: options?.signal ?? request.signal };
    const redirectUrl = this.#redirectUrl();
    const { attempts, sessions } = this.#web();
    const params = new URL(request.url).searchParams;
    const list = await attempts.read(request);
    const attempt = list.find((one) => one.state === params.get("state"));
    if (attempt === undefined) {
      throw new ZitadelAuthError("callback_invalid", {});
    }
    const { session } = await this.accept(params, attempt, redirectUrl, call);
    const cookies = await sessions.save(session, call);
    const rest = list.filter((one) => one !== attempt);
    return Object.freeze({
      session,
      cookies: Object.freeze([...cookies, await attempts.write(rest)]),
      returnTo: ZitadelReturnTo.resolve(
        attempt.return_to,
        redirectUrl,
        this.#parts.config.defaultReturnTo ?? "/",
      ),
    });
  }

  /**
   * Checks the answer of one login and exchanges the code. Each attempt works
   * once.
   * @internal
   */
  async accept(
    params: URLSearchParams,
    attempt: ZitadelLoginAttempt,
    redirectUrl: string,
    options?: ZitadelCallOptions,
  ): Promise<{ readonly set: ZitadelTokenSet; readonly session: ZitadelUserSession }> {
    const { services, tokenClient, hooks = [] } = this.#parts;
    const metadata = await this.#parts.metadata(options);
    let answer: ZitadelAuthorizeAnswer = {
      params,
      state: attempt.state,
      nonce: attempt.nonce,
      verifier: attempt.verifier,
      issuer: metadata.issuer,
      issuerRequired: metadata.authorizationResponseIssParameterSupported === true,
    };
    for (const step of [...this.#steps({}), ...(this.#parts.steps ?? [])]) {
      answer = await step.accept(answer, options);
    }
    const refused = params.get("error");
    if (refused !== null) {
      throw new ZitadelAuthError(
        "login_refused",
        {},
        { serverError: refused, serverDescription: params.get("error_description") ?? undefined },
      );
    }
    const code = params.get("code");
    if (!code) {
      throw new ZitadelAuthError("callback_invalid", {});
    }
    const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(attempt.state));
    const once = `zitadel:attempt:${base64Url(new Uint8Array(digest))}`;
    if (!(await services.cache.addIfAbsent(once, attemptSeconds, options))) {
      throw new ZitadelAuthError("callback_invalid", {});
    }
    const exchange = tokenClient.request(
      new ZitadelCodeGrant({
        code,
        verifier: attempt.verifier,
        redirectUrl,
        resources: attempt.resources?.map((one) => ZitadelResourceUrl.from(one)),
      }),
      options,
    );
    const answered = await exchange.catch(async (error: unknown) => {
      // A refused code must not hold a place in the cache, which anybody can
      // fill with made-up answers. The entry ends after a second.
      await services.cache.put(once, "", 1).catch(warn);
      throw error;
    });
    const set =
      answered.scopes.length > 0
        ? answered
        : {
            ...answered,
            scopes: (attempt.scopes ?? []).map((scope) => ZitadelScope.from(scope)),
          };
    let session = await this.#newSession(set, attempt.nonce, options);
    this.#checkAsked(session, attempt);
    if (attempt.resources?.length) {
      // Only these can get an own token later.
      session = session.with({
        requestedResources: new Map(
          attempt.resources.map((one) => [
            ZitadelResourceUrl.from(one),
            attempt.projects?.[one] as ZitadelProjectId | undefined,
          ]),
        ),
      });
    }
    for (const hook of hooks) {
      session = await run(hook, session, options ?? {});
    }
    return { set, session };
  }

  #web(): { readonly sessions: ZitadelSessions; readonly attempts: ZitadelAttemptCookie } {
    const { sessions, attempts } = this.#parts;
    if (sessions === undefined || attempts === undefined) {
      throw new ZitadelAuthError("config_invalid", { field: "secrets" });
    }
    return { sessions, attempts };
  }

  /**
   * Checks the ID token and builds the session. Also used by the loopback login.
   */
  async #newSession(
    set: ZitadelTokenSet,
    nonce: string,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelUserSession> {
    const { config, services, dialect } = this.#parts;
    if (set.idToken === undefined) {
      throw new ZitadelAuthError("token_invalid", {});
    }
    const metadata = await this.#parts.metadata(options);
    const keys = await this.#parts.keys(options);
    const claims = await new ZitadelJwt({
      clock: services.clock,
      leewaySeconds: config.leewaySeconds,
      algorithms: this.#parts.algorithms,
    }).verify(set.idToken.reveal(), (kid) => keys.keys(kid), {
      issuer: metadata.issuer,
      audiences: [config.clientId as ZitadelClientId],
    });
    // A token that was made for another client names it in `azp`.
    const foreign = claims.azp !== undefined && claims.azp !== config.clientId;
    if (claims.nonce !== nonce || foreign) {
      throw new ZitadelAuthError("token_invalid", {});
    }
    const principal = dialect.principal(claims);
    const { nonce: _n, at_hash: _a, c_hash: _c, exp: _e, iat: _i, ...kept } = claims;
    const now = services.clock.now();
    return new ZitadelUserSession(
      {
        id: randomValue(services.random) as ZitadelSessionId,
        userId: principal.id as ZitadelUserId,
        serverSessionId:
          typeof claims.sid === "string" ? (claims.sid as ZitadelServerSessionId) : undefined,
        team: principal.team,
        authTime: principal.authTime,
        acr: principal.acr,
        amr: principal.amr,
        actor: principal.actor,
        claims: kept,
        tokens: set,
        createdAt: now,
        lastUsed: now,
      },
      { clock: services.clock },
    );
  }

  #checkAsked(session: ZitadelUserSession, attempt: ZitadelLoginAttempt): void {
    if (attempt.team !== undefined && session.team !== attempt.team) {
      throw new ZitadelAuthError("login_refused", {});
    }
    const { services, config, mfaAcrValues = ["mfa"] } = this.#parts;
    if (
      attempt.assurance !== undefined &&
      !meetsAssurance(attempt.assurance, session, {
        now: services.clock.now(),
        leewaySeconds: config.leewaySeconds ?? 60,
        mfaAcrValues,
      })
    ) {
      throw new ZitadelAuthError("assurance_required", {});
    }
  }

  #steps(start: ZitadelLoginStartOptions): readonly ZitadelAuthorizeStep[] {
    const { services, mfaAcrValues } = this.#parts;
    return [
      new ZitadelStateStep(services.random),
      new ZitadelPkceStep(services.random),
      new ZitadelIssuerStep(),
      ...(start.resources?.length ? [new ZitadelResourceStep(start.resources)] : []),
      ...(start.assurance ? [new ZitadelAssuranceStep(start.assurance, mfaAcrValues)] : []),
    ];
  }

  #redirectUrl(): string {
    const { redirectUrl } = this.#parts.config;
    if (redirectUrl === undefined) {
      throw new ZitadelAuthError("config_invalid", { field: "redirectUrl" });
    }
    return redirectUrl;
  }
}

async function run(
  hook: ZitadelLoginHook,
  session: ZitadelUserSession,
  options: ZitadelCallOptions,
): Promise<ZitadelUserSession> {
  let next: ZitadelUserSession;
  try {
    next = await hook.afterLogin(session, options);
  } catch (cause) {
    if (ZitadelAuthError.is(cause, "login_refused")) {
      throw cause;
    }
    throw new ZitadelAuthError("login_refused", {}, { cause });
  }
  if (
    next.userId !== session.userId ||
    next.serverSessionId !== session.serverSessionId ||
    next.tokens !== session.tokens
  ) {
    throw new ZitadelAuthError("config_invalid", { field: "loginHooks" });
  }
  return next;
}
