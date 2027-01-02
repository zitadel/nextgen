import {
  type ZitadelTokenSet,
  ZitadelTokenRenewer,
  ZitadelAssertionGrant,
  type ZitadelGrant,
  ZitadelServiceGrant,
  type ZitadelTokenClient,
} from "../grant/grant.ts";
import type {
  ZitadelProjectId,
  ZitadelResourceUrl,
  ZitadelScope,
  ZitadelUserId,
} from "../identifier/identifier.ts";
import type { ZitadelProofSender } from "../proof/signature.ts";
import {
  ZitadelAccessToken,
  type ZitadelCredential,
  type ZitadelRefreshToken,
  ZitadelSealer,
  ZitadelSecret,
} from "../credential/credential.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import { base64Url, type ZitadelSigner, ZitadelThumbprint } from "../jose/jose.ts";
import type { ZitadelCallOptions, ZitadelServices } from "../port/port.ts";
import type { ZitadelUserSession } from "../session/session.ts";

/**
 * Gives a valid token for one API.
 */
export interface ZitadelTokenSource {
  token(options?: ZitadelCallOptions): Promise<ZitadelAccessToken>;

  /**
   * The proof of the application, added by {@link authorizedFetch}.
   */
  readonly proof?: ZitadelProofSender | undefined;
}

/** The revoked tokens and the cache keys of the sources of one ZitadelTokens. */
interface Revocations {
  readonly tokens: Set<string>;
  readonly keys: Set<string>;
}

const revocationsOf = new WeakMap<ZitadelServiceTokenSource, Revocations>();

// The most token sources that one ZitadelTokens keeps, and the most that one signer keeps.
const maxSources = 1000;
const maxSourcesPerSigner = 100;

/** Replaces the cache entry with one that reads as absent, if it holds the token. */
async function forget(
  services: ZitadelServices,
  sealer: ZitadelSealer,
  key: string,
  token: string,
): Promise<void> {
  const sealed = await services.cache.get(key);
  const plain = sealed ? await sealer.open("service-token", sealed) : undefined;
  if (plain !== undefined && (JSON.parse(plain) as { Token: string }).Token === token) {
    await services.cache.put(key, "", 1);
  }
}

/**
 * Waits for the work, and rejects as soon as the signal aborts. The work goes on,
 * so other callers still get its result.
 */
function untilAborted<T>(work: Promise<T>, signal: AbortSignal | undefined): Promise<T> {
  if (signal === undefined) {
    return work;
  }
  return new Promise<T>((resolve, reject) => {
    const stop = () => reject(signal.reason);
    signal.addEventListener("abort", stop, { once: true });
    work.then(resolve, reject).finally(() => signal.removeEventListener("abort", stop));
  });
}

/**
 * Tokens for the application itself. The token is cached sealed, and renewed 30
 * seconds before it expires.
 *
 * @example
 * ```ts
 * const source = auth.tokens.service({ scopes: [ZitadelScope.from("orders:read")] });
 * const token = await source.token();
 * ```
 */
export class ZitadelServiceTokenSource implements ZitadelTokenSource {
  readonly #client: ZitadelTokenClient;
  readonly #services: ZitadelServices;
  readonly #sealer: ZitadelSealer | undefined;
  readonly #grant: ZitadelGrant;
  readonly #id: () => Promise<string>;
  readonly #shared: boolean;
  #held: { readonly token: ZitadelAccessToken; readonly until: number } | undefined;
  #pending: Promise<ZitadelAccessToken> | undefined;

  readonly proof: ZitadelProofSender | undefined;

  constructor(options: {
    readonly client: ZitadelTokenClient;
    readonly services: ZitadelServices;
    /**
     * Without it the token stays in this object and never enters the cache.
     */
    readonly sealer?: ZitadelSealer | undefined;
    readonly scopes?: readonly ZitadelScope[] | undefined;
    readonly resources?: readonly ZitadelResourceUrl[] | undefined;
    /**
     * Default: client credentials.
     */
    readonly grant?: ZitadelGrant | undefined;
    /**
     * Tells cached tokens of different applications apart.
     */
    readonly id?: string | (() => Promise<string>) | undefined;
    readonly proof?: ZitadelProofSender | undefined;
  }) {
    this.proof = options.proof;
    this.#client = options.client;
    this.#services = options.services;
    this.#sealer = options.sealer;
    this.#grant = options.grant ?? new ZitadelServiceGrant(options);
    const { id = "" } = options;
    // A bound token works with one key only, so keys never share a token.
    const key = async () => {
      const print = await (
        options.proof as { thumbprint?(): Promise<string> } | undefined
      )?.thumbprint?.();
      return print === undefined ? "" : `\0dpop:${print}`;
    };
    this.#id = async () =>
      [
        (typeof id === "string" ? id : await id()) + (await key()),
        options.resources?.join(" ") ?? "",
        options.scopes?.join(" ") ?? "",
      ].join("\0");
    // Another grant without a name of its own can be another client.
    this.#shared = options.grant === undefined || options.id !== undefined;
  }

  async token(options?: ZitadelCallOptions): Promise<ZitadelAccessToken> {
    options?.signal?.throwIfAborted();
    if (
      this.#held !== undefined &&
      this.#held.until > this.#services.clock.now().getTime() &&
      !revocationsOf.get(this)?.tokens.has(this.#held.token.reveal())
    ) {
      return this.#held.token;
    }
    this.#pending ??= this.#fetch().finally(() => {
      this.#pending = undefined;
    });
    return untilAborted(this.#pending, options?.signal);
  }

  async #fetch(): Promise<ZitadelAccessToken> {
    const digest = await crypto.subtle.digest(
      "SHA-256",
      new TextEncoder().encode(await this.#id()),
    );
    const key = `zitadel:token:${base64Url(new Uint8Array(digest))}`;
    const now = this.#services.clock.now().getTime();
    const sealer = this.#shared ? this.#sealer : undefined;
    const revocations = revocationsOf.get(this);
    if (sealer !== undefined) {
      revocations?.keys.add(key);
    }
    const sealed = sealer && (await this.#services.cache.get(key));
    const plain = sealed ? await sealer?.open("service-token", sealed) : undefined;
    if (plain !== undefined) {
      const cached = JSON.parse(plain) as { Token: string; Expires: string };
      const until = Date.parse(cached.Expires) - 30_000;
      if (until > now && !revocations?.tokens.has(cached.Token)) {
        this.#held = { token: ZitadelAccessToken.from(cached.Token), until };
        return this.#held.token;
      }
    }
    const set = await this.#client.request(this.#grant);
    const until = (set.expiresAt?.getTime() ?? now + 60_000) - 30_000;
    this.#held = { token: set.accessToken, until };
    const life = Math.floor((until - now) / 1000);
    if (sealer !== undefined && set.expiresAt !== undefined && life > 0) {
      const value = { Token: set.accessToken.reveal(), Expires: set.expiresAt.toISOString() };
      await this.#services.cache.put(
        key,
        await sealer.seal("service-token", JSON.stringify(value)),
        life,
      );
      if (revocations?.tokens.has(value.Token)) {
        await forget(this.#services, sealer, key, value.Token).catch(() => undefined);
      }
    }
    return set.accessToken;
  }
}

function cacheKey(wanted: {
  readonly scopes?: readonly ZitadelScope[];
  readonly resources?: readonly ZitadelResourceUrl[];
}): string {
  return `${wanted.scopes?.join(" ") ?? ""}|${wanted.resources?.join(" ") ?? ""}`;
}

/**
 * The calls that get, renew and cancel tokens.
 *
 * @example
 * ```ts
 * const source = auth.tokens.service();
 * ```
 */
export class ZitadelTokens {
  readonly #signed = new WeakMap<ZitadelSigner, Map<string, ZitadelServiceTokenSource>>();
  readonly #client: ZitadelTokenClient;
  readonly #services: ZitadelServices;
  readonly #sealer: ZitadelSealer | undefined;
  readonly #clientId: string;
  readonly #sources = new Map<string, ZitadelServiceTokenSource>();
  readonly #revocations: Revocations = { tokens: new Set(), keys: new Set() };
  readonly #renewer: ZitadelTokenRenewer;
  readonly #replacesAccessToken: boolean;
  readonly #issuer: string | undefined;
  readonly #proof: ZitadelProofSender | undefined;
  readonly #loginUrl: ((resource: ZitadelResourceUrl) => URL | undefined) | undefined;
  readonly #projectScopes:
    | ((projects: readonly ZitadelProjectId[]) => readonly ZitadelScope[])
    | undefined;

  constructor(options: {
    readonly client: ZitadelTokenClient;
    readonly services: ZitadelServices;
    readonly sealer?: ZitadelSealer | undefined;
    readonly clientId: string;
    /**
     * Without `secrets`, the renewed tokens are sealed with a key of this process.
     */
    readonly renewer?: ZitadelTokenRenewer | undefined;
    /**
     * ZITADEL v4: each renewal cancels the access token before it.
     */
    readonly replacesAccessToken?: boolean | undefined;
    /**
     * The audience of {@link ZitadelTokens.assertion}.
     */
    readonly issuer?: string | undefined;
    /**
     * The proof of the application.
     */
    readonly proof?: ZitadelProofSender | undefined;
    /**
     * Where a login for one more API starts.
     */
    readonly loginUrl?: ((resource: ZitadelResourceUrl) => URL | undefined) | undefined;
    /**
     * The scopes that name ZITADEL projects.
     */
    readonly projectScopes?:
      | ((projects: readonly ZitadelProjectId[]) => readonly ZitadelScope[])
      | undefined;
  }) {
    this.#projectScopes = options.projectScopes;
    this.#loginUrl = options.loginUrl;
    this.#renewer =
      options.renewer ??
      new ZitadelTokenRenewer(
        options.client,
        options.sealer ??
          new ZitadelSealer([
            ZitadelSecret.from(base64Url(crypto.getRandomValues(new Uint8Array(32)))),
          ]),
        options.services,
      );
    this.#replacesAccessToken = options.replacesAccessToken ?? false;
    this.#client = options.client;
    this.#services = options.services;
    this.#sealer = options.sealer;
    this.#clientId = options.clientId;
    this.#issuer = options.issuer;
    this.#proof = options.proof;
  }

  /**
   * The token source of the application itself, one for each set of scopes.
   *
   * @param options.credential another way to prove the application. Its tokens
   * stay in the source and are not shared.
   */
  service(
    options: {
      readonly scopes?: readonly ZitadelScope[] | undefined;
      readonly resource?: ZitadelResourceUrl | undefined;
      /**
       * ZITADEL v4 projects that the token is for.
       */
      readonly projects?: readonly ZitadelProjectId[] | undefined;
      readonly credential?: ZitadelCredential | undefined;
    } = {},
  ): ZitadelTokenSource {
    const { credential } = options;
    const wanted = this.#wanted(options);
    if (credential !== undefined) {
      const own = new ZitadelServiceTokenSource({
        ...wanted,
        client: this.#client.withCredential(credential),
        services: this.#services,
        proof: this.#proof,
      });
      revocationsOf.set(own, this.#revocations);
      return own;
    }
    return this.#source(cacheKey(wanted), {
      ...wanted,
      id: [this.#issuer ?? "", this.#clientId].join("\n"),
    });
  }

  /**
   * The token source of a service account that signs a JWT in place of a
   * secret, RFC 7523.
   *
   * @param subject the ID of the service account.
   * @throws ZitadelAuthError `config_invalid`
   */
  assertion(
    subject: ZitadelUserId | string,
    signer: ZitadelSigner,
    options: {
      readonly scopes?: readonly ZitadelScope[] | undefined;
      readonly resource?: ZitadelResourceUrl | undefined;
      readonly projects?: readonly ZitadelProjectId[] | undefined;
    } = {},
  ): ZitadelTokenSource {
    const audience = this.#issuer;
    if (!subject || signer === undefined || audience === undefined) {
      throw new ZitadelAuthError("config_invalid", { field: "assertion" });
    }
    const grant = new ZitadelAssertionGrant({
      signer,
      subject,
      audience,
      ...this.#wanted(options),
      clock: this.#services.clock,
    });
    // The key ID of a signer is known only after its key is read.
    const id = async () => {
      await (signer as { ready?(): Promise<void> }).ready?.();
      const key = signer.publicKey();
      return [
        `assertion:${subject}`,
        key.keyId ?? "",
        await ZitadelThumbprint.of(key),
        audience,
        this.#clientId,
      ].join("\n");
    };
    const wanted = this.#wanted(options);
    let own = this.#signed.get(signer);
    if (own === undefined) {
      own = new Map();
      this.#signed.set(signer, own);
    }
    return this.#source(
      `${subject}|${cacheKey(wanted)}`,
      { ...wanted, grant, id },
      own,
      maxSourcesPerSigner,
    );
  }

  // The scopes and the resources of a source, as the grants take them.
  #wanted(options: {
    readonly scopes?: readonly ZitadelScope[] | undefined;
    readonly resource?: ZitadelResourceUrl | undefined;
    readonly projects?: readonly ZitadelProjectId[] | undefined;
  }): {
    readonly scopes?: readonly ZitadelScope[];
    readonly resources?: readonly ZitadelResourceUrl[];
  } {
    const { resource, projects = [] } = options;
    const own = projects.length > 0 ? (this.#projectScopes?.(projects) ?? []) : [];
    const scopes = [...(options.scopes ?? []), ...own];
    return {
      ...(scopes.length > 0 && { scopes }),
      ...(resource !== undefined && { resources: [resource] }),
    };
  }

  #source(
    key: string,
    options: Partial<ConstructorParameters<typeof ZitadelServiceTokenSource>[0]>,
    sources = this.#sources,
    limit = maxSources,
  ): ZitadelServiceTokenSource {
    let source = sources.get(key);
    if (source === undefined) {
      // The oldest source goes first, so the keys of one caller cannot grow without limit.
      while (sources.size >= limit) {
        sources.delete(sources.keys().next().value as string);
      }
      source = new ZitadelServiceTokenSource({
        ...options,
        client: this.#client,
        services: this.#services,
        sealer: this.#sealer,
        proof: this.#proof,
      });
      sources.set(key, source);
      revocationsOf.set(source, this.#revocations);
    }
    return source;
  }

  /**
   * A session that also holds a token for one more API, RFC 8707. Save it.
   *
   * @throws ZitadelAuthError `config_invalid` for a resource that the login did
   * not ask for, `token_invalid` for a new token with another audience, or
   * `login_required` without a refresh token. It is also `login_required`, with
   * the address of a login for the resource, when a server such as ZITADEL v5
   * has no grant for it (`invalid_target`).
   */
  async accessTokenFor(
    session: ZitadelUserSession,
    resource: ZitadelResourceUrl,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelUserSession> {
    const held = session.resourceTokens.get(resource);
    if (held === undefined && !session.requestedResources.has(resource)) {
      throw new ZitadelAuthError("config_invalid", { field: "resource" });
    }
    const soon = this.#services.clock.now().getTime() + 30_000;
    if (held !== undefined && (held.expiresAt === undefined || held.expiresAt.getTime() > soon)) {
      return session;
    }
    const refresh = session.tokens.refreshToken;
    if (refresh === undefined) {
      throw new ZitadelAuthError("login_required", { loginUrl: undefined });
    }
    let set: ZitadelTokenSet;
    try {
      set = await this.#renewer.renew(session.tokens, { signal: options?.signal, resource });
    } catch (error) {
      // Such a server grants each API with a login of its own.
      if (
        !this.#replacesAccessToken &&
        ZitadelAuthError.is(error, "server_refused") &&
        error.serverError === "invalid_target"
      ) {
        const loginUrl = this.#loginUrl?.(resource);
        throw new ZitadelAuthError("login_required", { loginUrl }, { cause: error });
      }
      throw error;
    }
    // A rotated refresh token replaces the old one, which no longer works. ZITADEL v4
    // also cancels the old access token, also when the new one is refused below.
    const main = this.#replacesAccessToken
      ? { accessToken: set.accessToken, expiresAt: set.expiresAt }
      : {};
    const next = session.with({
      tokens: { ...session.tokens, ...main, refreshToken: set.refreshToken ?? refresh },
    });
    // ZITADEL v4 ignores the resource and names the project instead.
    const project = session.requestedResources.get(resource);
    const audience = this.#replacesAccessToken ? (project ?? resource) : resource;
    if (!names(set.accessToken.reveal(), audience)) {
      throw new ZitadelResourceTokenError(next);
    }
    const resourceTokens = new Map(session.resourceTokens);
    resourceTokens.set(resource, {
      ...set,
      refreshToken: undefined,
      idToken: undefined,
      scopes: set.scopes.length > 0 ? set.scopes : (held?.scopes ?? []),
    });
    return next.with({ resourceTokens });
  }

  /**
   * The token source of a session, for an authorized `fetch`.
   */
  session(session: ZitadelUserSession): ZitadelTokenSource {
    return { token: async () => session.accessToken(), proof: this.#proof };
  }

  /**
   * Cancels a token at the server, RFC 7009. The token sources give it no more,
   * and it is removed from the cache.
   */
  async revoke(
    token: ZitadelRefreshToken | ZitadelAccessToken,
    options?: ZitadelCallOptions,
  ): Promise<void> {
    try {
      await this.#client.revoke(token, options);
    } finally {
      const revoked = token.reveal();
      this.#revocations.tokens.add(revoked);
      const [oldest] = this.#revocations.tokens;
      if (this.#revocations.tokens.size > 10_000 && oldest !== undefined) {
        this.#revocations.tokens.delete(oldest);
      }
      const sealer = this.#sealer;
      if (sealer !== undefined) {
        await Promise.allSettled(
          [...this.#revocations.keys].map((key) => forget(this.#services, sealer, key, revoked)),
        );
      }
    }
  }
}

/**
 * A new token for an API was refused because it is for another audience. The
 * server has rotated the refresh token, so save `session`.
 *
 * @example
 * ```ts
 * if (error instanceof ZitadelResourceTokenError) {
 *   await auth.sessions.save(error.session);
 * }
 * ```
 */
export class ZitadelResourceTokenError extends ZitadelAuthError<"token_invalid"> {
  readonly session: ZitadelUserSession;

  constructor(session: ZitadelUserSession) {
    super("token_invalid", {});
    this.session = session;
  }
}

// Whether the token names the audience. An opaque token cannot be read here.
function names(token: string, audience: string): boolean {
  let claims: { readonly aud?: unknown };
  try {
    const [, payload = "", signature] = token.split(".");
    if (signature === undefined) {
      return true;
    }
    claims = JSON.parse(atob(payload.replaceAll("-", "+").replaceAll("_", "/"))) as typeof claims;
  } catch {
    return true;
  }
  return [claims.aud].flat().includes(audience);
}
