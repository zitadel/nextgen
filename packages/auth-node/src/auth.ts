import { checkConfig, type ZitadelAuthConfig } from "./config/config.ts";
import {
  type ZitadelCredential,
  ZitadelPublicCredential,
  ZitadelSealer,
  ZitadelSecretCredential,
} from "./credential/credential.ts";
import {
  type ZitadelDialect,
  type ZitadelPrincipal,
  type ZitadelTokenVerifier,
  ZitadelV4Dialect,
} from "./dialect/dialect.ts";
import { ZitadelAuthError } from "./failure/failure.ts";
import type { ZitadelResourceUrl, ZitadelTeamId } from "./identifier/identifiers.ts";
import { ZitadelKeySet } from "./jose/jose.ts";
import { ZitadelTokenClient, ZitadelTokenRenewer } from "./grant/grant.ts";
import { ZitadelGuards, type ZitadelGuard } from "./guard/guard.ts";
import { ZitadelHostedProxy } from "./proxy/proxy.ts";
import { ZitadelHostedSession } from "./session/hosted.ts";
import { ZitadelAttemptCookie, ZitadelLogin, type ZitadelLoginParts } from "./login/login.ts";
import { ZitadelLogout, type ZitadelLogoutReceiver } from "./logout/logout.ts";
import { ZitadelDiscovery, isSecureUrl, type ZitadelServerMetadata } from "./metadata/metadata.ts";
import { ZitadelRouteHandler, ZitadelSessionMiddleware } from "./middleware/middleware.ts";
import type { ZitadelAuthOptions } from "./options.ts";
import {
  type ZitadelAction,
  type ZitadelAnswer,
  type ZitadelObjectRef,
  ZitadelPermissions,
  ZitadelRoleDecider,
  ZitadelScopeDecider,
  type ZitadelSubject,
} from "./permission/permission.ts";
import { createServices, type ZitadelCallOptions, type ZitadelServices } from "./port/port.ts";
import {
  ZitadelLocalVerifier,
  ZitadelProtectedResource,
  type ZitadelProtectedResourceOptions,
  ZitadelRemoteVerifier,
  ZitadelTokenFormVerifier,
} from "./resource/resource.ts";
import {
  ZitadelCookieSession,
  ZitadelSessions,
  ZitadelStoredSession,
  type ZitadelUserSessionSource,
} from "./session/session.ts";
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
  const runtime = globalThis as {
    process?: {
      getBuiltinModule?: (name: string) => {
        channel(name: string): { publish(value: unknown): void };
      };
    };
  };
  const code = ZitadelAuthError.is(error) ? error.code : "unknown";
  runtime.process
    ?.getBuiltinModule?.("node:diagnostics_channel")
    ?.channel("zitadel:auth")
    .publish({ level: "warn", code });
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
  #login: ZitadelLogin | undefined;
  #source: ZitadelUserSessionSource | undefined;
  readonly #web:
    | {
        readonly sessions: ZitadelSessions;
        readonly login: ZitadelLogin;
        readonly logout: ZitadelLogout;
        readonly guards: ZitadelGuards;
      }
    | undefined;

  constructor(config: ZitadelAuthConfig, options: ZitadelAuthOptions = {}) {
    this.config = checkConfig(config);
    this.options = options;
    const { clientId, clientSecret, leewaySeconds = 60 } = this.config;
    if (clientSecret !== undefined && options.credential !== undefined) {
      throw new ZitadelAuthError("config_invalid", { field: "clientSecret, credential" });
    }
    this.#checkMetadata(options.serverMetadata);
    this.services = createServices(options);
    this.dialect = options.dialect ?? new ZitadelV4Dialect();
    this.#discovery = new ZitadelDiscovery(this.services);
    let keySet: ZitadelKeySet | undefined;
    const given = options.signingKeys;
    this.#keys = async (call) => {
      if (given !== undefined) {
        return { keys: async () => given };
      }
      if (keySet === undefined) {
        const { keysUrl } = await this.metadata(call);
        if (keysUrl === undefined) {
          throw new ZitadelAuthError("server_refused", {});
        }
        keySet ??= new ZitadelKeySet(keysUrl, this.services);
      }
      return keySet;
    };
    const credential: ZitadelCredential =
      options.credential ??
      (clientSecret
        ? new ZitadelSecretCredential(clientId, clientSecret)
        : new ZitadelPublicCredential(clientId));
    this.credential = credential;
    const metadata = (call?: ZitadelCallOptions): Promise<ZitadelServerMetadata> =>
      this.metadata(call);
    this.tokenClient = new ZitadelTokenClient({
      metadata,
      credential,
      services: this.services,
      clientId: this.config.clientId,
    });
    const sealer = this.config.secrets ? new ZitadelSealer(this.config.secrets) : undefined;
    const renewer = sealer && new ZitadelTokenRenewer(this.tokenClient, sealer, this.services);
    this.tokens = new ZitadelTokens({
      client: this.tokenClient,
      services: this.services,
      sealer,
      clientId,
      renewer,
      replacesAccessToken: this.dialect instanceof ZitadelV4Dialect,
      issuer: this.config.issuer,
      proof: options.proofSender,
      loginUrl: (resource) => {
        if (this.config.redirectUrl === undefined) {
          return undefined;
        }
        const url = new URL("login", this.config.redirectUrl);
        url.searchParams.set("resource", resource);
        return url;
      },
      projectScopes: (projects) => this.dialect.scopes(undefined, undefined, projects),
    });
    this.tokenVerifier =
      options.tokenVerifier ??
      new ZitadelTokenFormVerifier(
        new ZitadelLocalVerifier({
          keys: this.#keys,
          dialect: this.dialect,
          clock: this.services.clock,
          leewaySeconds,
          algorithms: options.algorithms,
        }),
        new ZitadelRemoteVerifier(this.tokenClient, { dialect: this.dialect }),
      );
    this.permissions = new ZitadelPermissions([
      ...(options.decider ? [options.decider] : []),
      new ZitadelRoleDecider(),
      new ZitadelScopeDecider(),
    ]);
    this.#web =
      sealer === undefined
        ? undefined
        : this.#buildWeb(sealer, metadata, renewer as ZitadelTokenRenewer);
  }

  get issuer(): string {
    return this.config.issuer;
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
   * The ready-made guards. Without web settings only API guards work.
   */
  get guards(): ZitadelGuards {
    return this.#needWeb().guards;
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
    await this.metadata(options);
    await (await this.#keys(options)).keys();
  }

  /**
   * The login, callback, logout and back-channel routes.
   */
  routes(): (request: Request) => Promise<Response> {
    const { login, logout } = this.#needWeb();
    const source = this.#source;
    const hosted = source instanceof ZitadelHostedSession ? source : undefined;
    const receivers: Readonly<Record<string, ZitadelLogoutReceiver>> =
      this.options.logoutReceivers ??
      (source instanceof ZitadelStoredSession && source.index !== undefined
        ? { "backchannel-logout": logout.backChannel() }
        : {});
    const handler = new ZitadelRouteHandler({
      redirectUrl: this.config.redirectUrl as string,
      login: hosted === undefined ? login : undefined,
      logout,
      receivers,
      proxy:
        hosted === undefined
          ? undefined
          : new ZitadelHostedProxy({
              hosted,
              server: this.config.issuer,
              app: this.config.redirectUrl as string,
            }).fetch,
    });
    return (request) => handler.handle(request);
  }

  /**
   * The middleware that loads and renews the session before the handler.
   */
  middleware(): ZitadelSessionMiddleware {
    return new ZitadelSessionMiddleware(this.sessions);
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
    return new ZitadelProtectedResource(address, {
      ...options,
      issuer: options.issuer ?? this.config.issuer,
      verifier: options.verifier ?? this.tokenVerifier,
    });
  }

  /**
   * Asks one question about a role, a scope or an action.
   */
  async can(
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
   * Asks the same question for many objects. The answers keep their order.
   */
  canAll(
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

  #buildWeb(
    sealer: ZitadelSealer,
    metadata: (call?: ZitadelCallOptions) => Promise<ZitadelServerMetadata>,
    renewer: ZitadelTokenRenewer,
  ): {
    sessions: ZitadelSessions;
    login: ZitadelLogin;
    logout: ZitadelLogout;
    guards: ZitadelGuards;
  } {
    const { config, services, options, dialect } = this;
    const lifetime = config.lifetime as NonNullable<ZitadelAuthConfig["lifetime"]>;
    const redirectUrl = config.redirectUrl as string;
    const secure = redirectUrl.startsWith("https:");
    const chosen = options.sessionSource;
    const source: ZitadelUserSessionSource =
      chosen instanceof ZitadelHostedSession
        ? chosen.forServer(config.issuer, !secure)
        : (chosen ?? new ZitadelCookieSession({ sealer, lifetime, clock: services.clock, secure }));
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
    const guards = new ZitadelGuards({
      sessions,
      dialect,
      login,
      verifier: this.tokenVerifier,
      permissions: this.permissions,
      clock: services.clock,
      leewaySeconds: config.leewaySeconds ?? 60,
      mfaAcrValues: options.mfaAcrValues ?? ["mfa"],
    });
    return { sessions, login, logout, guards };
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
    readonly login: ZitadelLogin;
    readonly logout: ZitadelLogout;
    readonly guards: ZitadelGuards;
  } {
    if (this.#web === undefined) {
      throw new ZitadelAuthError("config_invalid", { field: "redirectUrl" });
    }
    return this.#web;
  }
}
