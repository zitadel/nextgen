import type { ZitadelProjectId, ZitadelIdpId } from "../identifier/identifiers.ts";
import { server } from "../telemetry/channel.ts";
import { ZitadelAttributes } from "../telemetry/attributes.ts";
import { observe } from "../telemetry/channel.ts";
import {
  randomValue,
  type ZitadelAssurance,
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
import type { ZitadelSealer } from "../credential/credential.ts";
import type { ZitadelDialect } from "../dialect/dialect.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import {
  ZitadelResourceUrl,
  ZitadelScope,
  type ZitadelServerSessionId,
  type ZitadelSessionId,
  type ZitadelTeamId,
  type ZitadelUserId,
} from "../identifier/identifiers.ts";
import { base64Url, type ZitadelAlgorithm, ZitadelJwt, type ZitadelKeySet } from "../jose/jose.ts";
import { ZitadelCodeGrant, type ZitadelTokenClient, type ZitadelTokenSet } from "../grant/grant.ts";
import type { ZitadelServerMetadata } from "../metadata/metadata.ts";
import type { ZitadelCallOptions, ZitadelServices } from "../port/port.ts";
import {
  cookieName,
  readCookies,
  setCookie,
  type ZitadelSessions,
  ZitadelUserSession,
} from "../session/session.ts";

/**
 * What the login page must ask.
 */
export const ZitadelPrompt: {
  readonly None: "none";
  readonly Login: "login";
  readonly Consent: "consent";
  readonly SelectAccount: "select_account";
  readonly Create: "create";
} = Object.freeze({
  None: "none",
  Login: "login",
  Consent: "consent",
  SelectAccount: "select_account",
  Create: "create",
});

export type ZitadelPrompt = (typeof ZitadelPrompt)[keyof typeof ZitadelPrompt];

/**
 * What one login asks for.
 */
export interface ZitadelLoginStartOptions {
  /**
   * A path on the same site. A refused address is replaced by the default.
   */
  readonly returnTo?: string | undefined;
  readonly scopes?: readonly ZitadelScope[] | undefined;
  readonly team?: ZitadelTeamId | undefined;
  /**
   * The account name that the login page fills in.
   */
  readonly loginHint?: string | undefined;
  readonly idpHint?: ZitadelIdpId | undefined;
  readonly uiLocales?: readonly string[] | undefined;
  readonly prompt?: ZitadelPrompt | undefined;
  readonly assurance?: ZitadelAssurance | undefined;
  readonly resources?: readonly ZitadelResourceUrl[] | undefined;
  /**
   * Names the ZITADEL v4 project of each resource.
   */
  readonly projects?: ReadonlyMap<ZitadelResourceUrl, ZitadelProjectId> | undefined;
}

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
 * A location and the cookies to set.
 */
export interface ZitadelRedirect {
  readonly kind: "redirect";
  readonly location: string;
  readonly cookies: readonly string[];
}

/**
 * The result of a finished login.
 */
export interface ZitadelLoginResult {
  readonly session: ZitadelUserSession;
  readonly cookies: readonly string[];
  readonly returnTo: string;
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
 * Accepts a path of this site, or an address with the same origin as the
 * application. It refuses every form that a browser could read as another site.
 */
export const ZitadelReturnTo: {
  readonly resolve: (value: string | undefined, redirectUrl: string, fallback: string) => string;
} = Object.freeze({
  resolve(value: string | undefined, redirectUrl: string, fallback: string): string {
    // biome-ignore lint/suspicious/noControlCharactersInRegex: control characters are refused.
    if (!value || value !== value.trim() || /[\x00-\x1f\x7f\\]/.test(value)) {
      return fallback;
    }
    const base = new URL(redirectUrl);
    // Only a path, or a full address with a scheme: "orders" is neither.
    if (!value.startsWith("/") && !/^https?:\/\//i.test(value)) {
      return fallback;
    }
    const url = URL.parse(value, base);
    if (url === null || url.origin !== base.origin || url.username || url.password) {
      return fallback;
    }
    let path: string;
    try {
      path = decodeURIComponent(url.pathname);
    } catch {
      return fallback;
    }
    return path.startsWith("//") || path.startsWith("/\\")
      ? fallback
      : `${url.pathname}${url.search}${url.hash}`;
  },
});

/**
 * The record of one login. It never leaves the browser unsealed.
 */
export interface ZitadelLoginAttempt {
  readonly state: string;
  readonly nonce: string;
  readonly verifier: string;
  readonly return_to: string;
  readonly created_at: number;
  readonly team?: string | undefined;
  readonly assurance?: ZitadelAssurance | undefined;
  readonly resources?: readonly string[] | undefined;
  /**
   * The scopes of the login. A server does not repeat them in its answer when
   * it granted all of them.
   */
  readonly scopes?: readonly string[] | undefined;
  /**
   * The ZITADEL v4 project of each resource.
   */
  readonly projects?: Readonly<Record<string, string>> | undefined;
}

/**
 * The form of the assurance in the cookie, which all libraries share.
 */
interface WireAssurance {
  readonly MFA?: boolean | undefined;
  /**
   * Nanoseconds. Zero means no limit.
   */
  readonly MaxAge?: number | undefined;
  readonly ACRValues?: readonly string[] | null | undefined;
}

type WireAttempt = Omit<ZitadelLoginAttempt, "assurance"> & {
  readonly assurance: WireAssurance;
};

function toWireAttempt({ assurance, ...rest }: ZitadelLoginAttempt): WireAttempt {
  return {
    ...rest,
    assurance: {
      MFA: assurance?.mfa ?? false,
      // The other libraries read a whole number.
      MaxAge: Math.round((assurance?.maxAgeSeconds ?? 0) * 1e9),
      ACRValues: assurance?.acr ?? null,
    },
  };
}

function fromWireAttempt({ assurance, ...rest }: WireAttempt): ZitadelLoginAttempt {
  const { MFA, MaxAge, ACRValues } = assurance ?? {};
  if (!MFA && !MaxAge && !ACRValues?.length) {
    return rest;
  }
  return {
    ...rest,
    assurance: {
      ...(MFA && { mfa: true }),
      ...(MaxAge && { maxAgeSeconds: MaxAge / 1e9 }),
      ...(ACRValues?.length && { acr: ACRValues }),
    },
  };
}

const attemptName = "zitadel-attempt";
const attemptSeconds = 600;
const maxAttempts = 5;

/**
 * Keeps up to five login attempts in one sealed cookie, so that logins in two
 * tabs both succeed. An attempt is valid for ten minutes.
 *
 * @example
 * ```ts
 * const cookie = new ZitadelAttemptCookie(sealer, auth.services);
 * ```
 */
export class ZitadelAttemptCookie {
  readonly #sealer: ZitadelSealer;
  readonly #services: Pick<ZitadelServices, "clock">;
  readonly #secure: boolean;

  constructor(sealer: ZitadelSealer, services: Pick<ZitadelServices, "clock">, secure = true) {
    this.#sealer = sealer;
    this.#services = services;
    this.#secure = secure;
  }

  async read(request: Request): Promise<readonly ZitadelLoginAttempt[]> {
    const value = readCookies(request).get(cookieName(attemptName, this.#secure));
    const plain = value === undefined ? undefined : await this.#sealer.open("attempt", value);
    if (plain === undefined) {
      return [];
    }
    const now = this.#services.clock.now().getTime() / 1000;
    return (JSON.parse(plain) as WireAttempt[])
      .filter((one) => now < one.created_at + attemptSeconds)
      .map(fromWireAttempt);
  }

  /**
   * The `Set-Cookie` value. An empty list clears the cookie.
   */
  async write(attempts: readonly ZitadelLoginAttempt[]): Promise<string> {
    const name = cookieName(attemptName, this.#secure);
    // The oldest attempts are dropped until the cookie fits the browser limit.
    for (let list = attempts.slice(-maxAttempts); list.length > 0; list = list.slice(1)) {
      const value = await this.#sealer.seal("attempt", JSON.stringify(list.map(toWireAttempt)));
      if (value.length <= 4000) {
        return setCookie(name, value, attemptSeconds, this.#secure);
      }
    }
    return setCookie(name, "", 0, this.#secure);
  }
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
      client_id: config.clientId,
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
    const protectedValues = reserved.map((name) => request.params.get(name));
    for (const step of this.#parts.steps ?? []) {
      request = await step.prepare(request, options);
    }
    if (reserved.some((name, index) => request.params.get(name) !== protectedValues[index])) {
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
    const answered = await tokenClient.request(
      new ZitadelCodeGrant({
        code,
        verifier: attempt.verifier,
        redirectUrl,
        resources: attempt.resources?.map((one) => ZitadelResourceUrl.from(one)),
      }),
      options,
    );
    const set =
      answered.scopes.length > 0
        ? answered
        : {
            ...answered,
            scopes: (attempt.scopes ?? []).map((scope) => ZitadelScope.from(scope)),
          };
    let session = await this.newSession(set, attempt.nonce, options);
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
  async newSession(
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
      audiences: [config.clientId],
    });
    if (claims.nonce !== nonce) {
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
