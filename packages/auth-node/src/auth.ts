import { ZitadelDPoPSender } from "./proof/dpop.ts";
import type { ZitadelProofSender } from "./proof/signature.ts";
import { checkConfig, isHosted, type ZitadelAuthConfig } from "./config/config.ts";
import {
  type ZitadelCredential,
  ZitadelSealer,
  type ZitadelSecret,
} from "./credential/credential.ts";
import {
  type ZitadelDialect,
  type ZitadelPrincipal,
  type ZitadelTokenVerifier,
  ZitadelV4Dialect,
} from "./dialect/dialect.ts";
import { ZitadelAuthError } from "./failure/failure.ts";
import type {
  ZitadelClientId,
  ZitadelProjectId,
  ZitadelResourceUrl,
  ZitadelTeamId,
  ZitadelIssuer,
} from "./identifier/identifier.ts";
import { moveKeys, ZitadelKeySet } from "./jose/keyset.ts";
import { ZitadelTokenClient, ZitadelTokenRenewer } from "./grant/grant.ts";
import type { ZitadelGuard } from "./guard/guard.ts";
import { ownGuard, type ZitadelGuardParts, ZitadelGuards } from "./guard/guards.ts";
import { ZitadelHostedProxy } from "./proxy/proxy.ts";
import { ZitadelLogin, type ZitadelLoginParts } from "./login/login.ts";
import { loginPageUrl, ZitadelAttemptCookie } from "./login/redirect.ts";
import { ZitadelLogout, type ZitadelLogoutReceiver } from "./logout/logout.ts";
import { ZitadelDiscovery, isSecureUrl, type ZitadelServerMetadata } from "./metadata/metadata.ts";
import {
  checkReceivers,
  ZitadelRouteHandler,
  ZitadelSessionMiddleware,
} from "./middleware/middleware.ts";
import type { ZitadelAuthOptions } from "./options.ts";
import { createParts } from "./parts.ts";
import {
  type ZitadelAction,
  type ZitadelAnswer,
  type ZitadelObjectRef,
  ZitadelPermissions,
  ZitadelRoleDecider,
  ZitadelScopeDecider,
  type ZitadelSubject,
} from "./permission/permission.ts";
import type {
  ZitadelCache,
  ZitadelCallOptions,
  ZitadelClock,
  ZitadelServices,
} from "./port/port.ts";
import {
  bindPermissions,
  ZitadelProtectedResource,
  type ZitadelProtectedResourceOptions,
} from "./resource/resource.ts";
import {
  ZitadelLocalVerifier,
  ZitadelRemoteVerifier,
  ZitadelTokenFormVerifier,
} from "./resource/verifier.ts";
import {
  ZitadelSessions,
  type ZitadelUserSession,
  type ZitadelUserSessionSource,
} from "./session/session.ts";
import type { ZitadelMe } from "./session/me.ts";
import {
  ZitadelCookieSession,
  ZitadelHostedSession,
  ZitadelStoredSession,
} from "./session/sources.ts";
import { publishLog } from "./telemetry/channel.ts";
import { ZitadelTokens, type ZitadelTokenSource } from "./token/token.ts";

/**
 * Writes to the `zitadel:auth` diagnostics channel, where the runtime has one.
 *
 * @example
 * ```ts
 * warn(error);
 * ```
 */
export function warn(error: unknown): void {
  publishLog("warn", ZitadelAuthError.is(error) ? error.code : "unknown");
}

// The sender of proofs: the given one, or one for the DPoP key.
function proofSenderOf(
  { dpop, proofSender }: ZitadelAuthOptions,
  services: ZitadelServices,
): ZitadelProofSender | undefined {
  if (dpop === undefined) {
    return proofSender;
  }
  if (proofSender !== undefined) {
    throw new ZitadelAuthError("config_invalid", { field: "proofSender" });
  }
  return new ZitadelDPoPSender(dpop, { clock: services.clock });
}

/**
 * Everything that the application uses starts here. Building it checks the
 * settings and makes no call.
 *
 * @example
 * ```ts
 * const auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(process.env));
 * export default { fetch: auth.routes() };
 * ```
 */
export class ZitadelAuth {
  /** @internal */
  readonly services: ZitadelServices;
  readonly tokenClient: ZitadelTokenClient;
  readonly tokens: ZitadelTokens;
  readonly dialect: ZitadelDialect;
  readonly tokenVerifier: ZitadelTokenVerifier;
  readonly permissions: ZitadelPermissions;
  readonly config: ZitadelAuthConfig;
  readonly options: ZitadelAuthOptions;
  /**
   * How the application proves itself to the login server.
   */
  readonly credential: ZitadelCredential;
  readonly #discovery: ZitadelDiscovery;
  readonly #keys: (options?: ZitadelCallOptions) => Promise<Pick<ZitadelKeySet, "keys">>;
  readonly #verifierFor: (issuer: ZitadelIssuer) => ZitadelTokenVerifier;
  #login: ZitadelLogin | undefined;
  #source: ZitadelUserSessionSource | undefined;
  readonly #web:
    | {
        readonly sessions: ZitadelSessions;
        readonly login?: ZitadelLogin | undefined;
        readonly logout: ZitadelLogout;
      }
    | undefined;
  readonly #guardParts: ZitadelGuardParts;
  readonly #guards: ZitadelGuards;

  constructor(config: ZitadelAuthConfig, options: ZitadelAuthOptions = {}) {
    this.config = checkConfig(config);
    this.options = options;
    const { clientId, leewaySeconds = 60 } = this.config;
    this.#checkMetadata(options.serverMetadata);
    checkReceivers(options.logoutReceivers ?? {});
    const { services, dialect, credential } = createParts(this.config, options);
    this.services = services;
    this.dialect = dialect;
    this.#discovery = new ZitadelDiscovery(this.services);
    // The keys that there are stay in use while the metadata cannot be read, and until a new
    // address has returned a usable set.
    const keysOf = (metadata: (call?: ZitadelCallOptions) => Promise<ZitadelServerMetadata>) => {
      let keySet: ZitadelKeySet | undefined;
      let keySetUrl: string | undefined;
      return async (call?: ZitadelCallOptions) => {
        let keysUrl: string | undefined;
        try {
          ({ keysUrl } = await metadata(call));
        } catch (cause) {
          // Without metadata the keys that there are stay in use.
          const refused = cause instanceof ZitadelAuthError && cause.code !== "server_unavailable";
          if (keySet === undefined || refused) {
            throw cause;
          }
          return keySet;
        }
        if (keysUrl === undefined) {
          throw new ZitadelAuthError("server_refused", {});
        }
        if (keySet === undefined || keySetUrl !== keysUrl) {
          const next = new ZitadelKeySet(keysUrl, this.services);
          if (keySet !== undefined) {
            moveKeys(keySet, next);
          }
          keySet = next;
          keySetUrl = keysUrl;
        }
        return keySet;
      };
    };
    const given = options.signingKeys;
    this.#keys =
      given === undefined
        ? keysOf((call) => this.metadata(call))
        : async () => ({ keys: async () => given });
    this.credential = credential;
    const metadata = (call?: ZitadelCallOptions): Promise<ZitadelServerMetadata> =>
      this.metadata(call);
    const proofSender = proofSenderOf(options, this.services);
    const client = new ZitadelTokenClient({
      metadata,
      credential,
      services: this.services,
      clientId: this.config.clientId,
    });
    this.tokenClient =
      proofSender !== undefined && "thumbprint" in proofSender
        ? client.withDpop(proofSender as ZitadelDPoPSender)
        : client;
    const sealer = this.config.secrets ? new ZitadelSealer(this.config.secrets) : undefined;
    const renewer = sealer && new ZitadelTokenRenewer(this.tokenClient, sealer, this.services);
    this.tokens = new ZitadelTokens({
      client: this.tokenClient,
      services: this.services,
      sealer,
      clientId: clientId as ZitadelClientId,
      renewer,
      replacesAccessToken: this.dialect instanceof ZitadelV4Dialect,
      issuer: this.config.issuer,
      proof: proofSender,
      loginUrl: (resource) => {
        if (this.config.redirectUrl === undefined || isHosted(this.config)) {
          return undefined;
        }
        const url = new URL("login", this.config.redirectUrl);
        url.searchParams.set("resource", resource);
        return url;
      },
      projectScopes: (projects) => this.dialect.scopes(undefined, undefined, projects),
    });
    const local = (keys: (call?: ZitadelCallOptions) => Promise<Pick<ZitadelKeySet, "keys">>) =>
      new ZitadelLocalVerifier({
        keys,
        dialect: this.dialect,
        clock: this.services.clock,
        leewaySeconds,
        algorithms: options.algorithms,
      });
    this.tokenVerifier =
      options.tokenVerifier ??
      new ZitadelTokenFormVerifier(
        local(this.#keys),
        new ZitadelRemoteVerifier(this.tokenClient, { dialect: this.dialect }),
      );
    // Another issuer has its own keys, and never gets the credential of this application.
    const named = new Map<ZitadelIssuer, ZitadelTokenVerifier>();
    this.#verifierFor = (issuer) => {
      if (issuer === this.config.issuer || options.tokenVerifier !== undefined) {
        return this.tokenVerifier;
      }
      let found = named.get(issuer);
      if (found === undefined) {
        found = local(keysOf((call) => this.#discovery.discover(issuer, call)));
        named.set(issuer, found);
      }
      return found;
    };
    this.permissions = new ZitadelPermissions([
      ...(options.decider ? [options.decider] : []),
      new ZitadelRoleDecider(),
      new ZitadelScopeDecider(),
    ]);
    const hosted = this.#hostedSource();
    if (hosted !== undefined) {
      this.#web = this.#buildHosted(hosted, metadata);
    } else if (sealer !== undefined) {
      this.#web = this.#buildWeb(sealer, metadata, renewer as ZitadelTokenRenewer);
    }
    this.#guardParts = {
      sessions: this.#web?.sessions,
      dialect: this.dialect,
      login: this.#web?.login,
      verifier: this.tokenVerifier,
      permissions: this.permissions,
      clock: this.services.clock,
      leewaySeconds,
      mfaAcrValues: options.mfaAcrValues ?? ["mfa"],
      ...(hosted !== undefined && {
        loginPath: this.config.loginPath,
        signIn: this.config.signIn,
      }),
    };
    this.#guards = new ZitadelGuards(this.#guardParts);
  }

  get issuer(): string {
    return this.config.issuer;
  }

  /**
   * The cache of the application, for a replay guard of its own.
   */
  get cache(): ZitadelCache {
    return this.services.cache;
  }

  /**
   * The clock of the library.
   */
  get clock(): ZitadelClock {
    return this.services.clock;
  }

  get sessions(): ZitadelSessions {
    return this.#needWeb().sessions;
  }

  get login(): ZitadelLogin {
    // Without web settings it serves a loopback login only.
    this.#login ??= this.#web?.login ?? new ZitadelLogin(this.#loginParts());
    return this.#login;
  }

  get logout(): ZitadelLogout {
    return this.#needWeb().logout;
  }

  /**
   * Reads the own data of the signed-in user of the hosted mode. It takes the
   * session of the request, and there are no reads without one.
   */
  me(session: ZitadelUserSession | undefined): ZitadelMe | undefined {
    return this.#web?.sessions.hosted?.me(session);
  }

  /**
   * The ready-made guards. Without web settings only API guards work.
   */
  get guards(): ZitadelGuards {
    return this.#guards;
  }

  /**
   * The guard of a route that names none.
   */
  get defaultGuard(): ZitadelGuard {
    return this.options.defaultGuard ?? this.guards.login();
  }

  /**
   * The token source of the application itself.
   */
  get serviceTokenSource(): () => ZitadelTokenSource {
    return () => this.tokens.service();
  }

  /**
   * The metadata of the login server, discovered on the first use.
   */
  async metadata(options?: ZitadelCallOptions): Promise<ZitadelServerMetadata> {
    return this.options.serverMetadata ?? this.#discovery.discover(this.config.issuer, options);
  }

  /**
   * Reads the metadata and the keys now, not at the first request.
   */
  async ready(options?: ZitadelCallOptions): Promise<void> {
    // The hosted mode has no metadata or keys to read.
    if (isHosted(this.config)) {
      return;
    }
    await this.metadata(options);
    await (await this.#keys(options)).keys();
  }

  /**
   * The login, callback, logout and back-channel routes.
   */
  routes(): (request: Request) => Promise<Response> {
    const { sessions, login, logout } = this.#needWeb();
    const { redirectUrl, issuer, loginPath } = this.config;
    const source = this.#source;
    const { hosted } = sessions;
    const receivers: Readonly<Record<string, ZitadelLogoutReceiver>> =
      this.options.logoutReceivers ??
      (source instanceof ZitadelStoredSession && source.index !== undefined
        ? { "backchannel-logout": logout.backChannel() }
        : {});
    const { clientAddress } = this.options;
    const handler = new ZitadelRouteHandler({
      redirectUrl,
      login,
      logout,
      receivers,
      ...(hosted !== undefined && {
        host: (request: Request) => hosted.origin(request).host,
        proxy: new ZitadelHostedProxy({
          hosted,
          server: issuer,
          app: redirectUrl,
          loginPath,
          clientAddress,
        }).fetch,
      }),
    });
    return (request) => handler.handle(request);
  }

  /**
   * The middleware that loads and renews the session before the handler.
   */
  middleware(): ZitadelSessionMiddleware {
    return new ZitadelSessionMiddleware(this.sessions, this.dialect);
  }

  clientAddress(request: Request, ...rest: readonly unknown[]): string | undefined {
    return this.options.clientAddress?.(request, ...rest);
  }

  /**
   * One API that this application protects.
   */
  resource(
    address: ZitadelResourceUrl,
    options: ZitadelProtectedResourceOptions = {},
  ): ZitadelProtectedResource {
    const issuer = options.issuer ?? this.config.issuer;
    const resource = new ZitadelProtectedResource(address, {
      ...options,
      issuer,
      verifier: options.verifier ?? this.#verifierFor(issuer),
    });
    bindPermissions(resource, this.permissions);
    ownGuard(resource.guard(), this.#guardParts);
    return resource;
  }

  /**
   * Whether the caller has a role or a scope, or may do an action.
   * {@link ZitadelAuth.decide} gives the whole answer.
   */
  async can(
    principal: ZitadelPrincipal,
    subject: ZitadelSubject,
    options: ZitadelCallOptions & {
      readonly object?: ZitadelObjectRef | undefined;
      readonly team?: ZitadelTeamId | undefined;
    } = {},
  ): Promise<boolean> {
    const answer = await this.decide(principal, subject, options);
    return answer.allowed === true;
  }

  /**
   * Asks one question about a role, a scope or an action.
   */
  async decide(
    principal: ZitadelPrincipal,
    subject: ZitadelSubject,
    options: ZitadelCallOptions & {
      readonly object?: ZitadelObjectRef | undefined;
      readonly team?: ZitadelTeamId | undefined;
    } = {},
  ): Promise<ZitadelAnswer> {
    const { signal, object, team } = options;
    const [answer] = await this.permissions.decide([{ principal, subject, object, team }], {
      signal,
    });
    return answer as ZitadelAnswer;
  }

  /**
   * Whether the answer is yes for every object; true for no object.
   * {@link ZitadelAuth.decideAll} gives each answer.
   */
  async canAll(
    principal: ZitadelPrincipal,
    subject: ZitadelSubject,
    objects: readonly ZitadelObjectRef[],
    options?: ZitadelCallOptions,
  ): Promise<boolean> {
    const answers = await this.decideAll(principal, subject, objects, options);
    return answers.every((answer) => answer.allowed === true);
  }

  /**
   * Asks the same question for many objects. The answers keep their order.
   */
  decideAll(
    principal: ZitadelPrincipal,
    subject: ZitadelSubject,
    objects: readonly ZitadelObjectRef[],
    options?: ZitadelCallOptions,
  ): Promise<readonly ZitadelAnswer[]> {
    const questions = objects.map((object) => ({ principal, subject, object }));
    return this.permissions.decide(questions, options);
  }

  /**
   * A question about an action, which needs an own decider.
   */
  canAnswer(action: ZitadelAction): boolean {
    return this.permissions.canAnswer(action.kind);
  }

  #checkMetadata(metadata: ZitadelServerMetadata | undefined): void {
    if (metadata === undefined) {
      return;
    }
    if (
      metadata.issuer !== this.config.issuer ||
      !isSecureUrl(metadata.tokenEndpoint ?? "") ||
      (metadata.keysUrl === undefined && this.options.signingKeys === undefined)
    ) {
      throw new ZitadelAuthError("config_invalid", { field: "serverMetadata" });
    }
  }

  // The source of the hosted mode: the own one, or that of the settings.
  #hostedSource(): ZitadelHostedSession | undefined {
    const { config, services, options } = this;
    let source = options.sessionSource;
    if (source === undefined && isHosted(config)) {
      source = new ZitadelHostedSession({
        projectId: config.projectId as ZitadelProjectId,
        projectSecret: config.projectSecret as ZitadelSecret,
        fetch: services.fetch,
        clock: services.clock,
      });
    }
    if (!(source instanceof ZitadelHostedSession)) {
      return undefined;
    }
    const { redirectUrl, trustForwardedHeaders, proxyTimeoutMs } = config;
    return source.forServer(config.issuer, redirectUrl?.startsWith("http:") === true, {
      timeoutMs: proxyTimeoutMs,
      ...(redirectUrl === undefined && { perRequestOrigin: true }),
      ...(trustForwardedHeaders && { trustForwardedHeaders }),
    });
  }

  // In hosted mode the login runs in the web components, so there is no OIDC
  // login and no sealed state.
  #buildHosted(
    source: ZitadelHostedSession,
    metadata: (call?: ZitadelCallOptions) => Promise<ZitadelServerMetadata>,
  ): { sessions: ZitadelSessions; logout: ZitadelLogout } {
    const { config, services, options } = this;
    this.#source = source;
    const sessions = new ZitadelSessions({
      source,
      clock: services.clock,
      loginUrl: (team, origin) => {
        const base = config.redirectUrl ?? origin;
        const page = loginPageUrl(config.loginPath as string, new URL("http://app.invalid/"), {
          ...config.signIn,
          teamId: team,
        });
        return base === undefined ? undefined : new URL(page, base);
      },
    });
    const logout = new ZitadelLogout({
      config,
      services,
      metadata,
      keys: this.#keys,
      algorithms: options.algorithms,
      sessions,
      tokenClient: this.tokenClient,
      warn,
    });
    return { sessions, logout };
  }

  #buildWeb(
    sealer: ZitadelSealer,
    metadata: (call?: ZitadelCallOptions) => Promise<ZitadelServerMetadata>,
    renewer: ZitadelTokenRenewer,
  ): {
    sessions: ZitadelSessions;
    login: ZitadelLogin;
    logout: ZitadelLogout;
  } {
    const { config, services, options } = this;
    const lifetime = config.lifetime as NonNullable<ZitadelAuthConfig["lifetime"]>;
    const redirectUrl = config.redirectUrl as string;
    const secure = redirectUrl.startsWith("https:");
    const source: ZitadelUserSessionSource =
      options.sessionSource ??
      new ZitadelCookieSession({ sealer, lifetime, clock: services.clock, secure });
    this.#source = source;
    const sessions = new ZitadelSessions({
      source,
      renewer,
      clock: services.clock,
      locker: services.locker,
      timeoutMs: services.timeoutMs,
      loginUrl: (team) => {
        const url = new URL("login", redirectUrl);
        if (team !== undefined) {
          url.searchParams.set("team", team);
        }
        return url;
      },
    });
    const login = new ZitadelLogin({
      ...this.#loginParts(),
      sessions,
      attempts: new ZitadelAttemptCookie(sealer, services, secure),
    });
    const logout = new ZitadelLogout({
      config,
      services,
      metadata,
      keys: this.#keys,
      algorithms: options.algorithms,
      sessions,
      sealer,
      tokenClient: this.tokenClient,
      index: source instanceof ZitadelStoredSession ? source.index : undefined,
      warn,
    });
    return { sessions, login, logout };
  }

  #loginParts(): ZitadelLoginParts {
    const { config, services, dialect, options } = this;
    return {
      config,
      services,
      dialect,
      tokenClient: this.tokenClient,
      algorithms: options.algorithms,
      metadata: (call) => this.metadata(call),
      keys: this.#keys,
      steps: options.authorizeSteps,
      hooks: options.loginHooks,
      mfaAcrValues: options.mfaAcrValues,
    };
  }

  #needWeb(): {
    readonly sessions: ZitadelSessions;
    readonly login?: ZitadelLogin | undefined;
    readonly logout: ZitadelLogout;
  } {
    if (this.#web === undefined) {
      const field = this.config.clientId === undefined ? "clientId" : "redirectUrl";
      throw new ZitadelAuthError("config_invalid", { field });
    }
    return this.#web;
  }
}
