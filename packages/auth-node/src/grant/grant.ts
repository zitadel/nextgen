import type { ZitadelDPoPSender } from "../proof/dpop.ts";
import type { ZitadelClientId } from "../identifier/identifier.ts";
import { server } from "../telemetry/channel.ts";
import { ZitadelAttributes } from "../telemetry/telemetry.ts";
import { observe } from "../telemetry/channel.ts";
import {
  ZitadelAccessToken,
  type ZitadelCredential,
  ZitadelIdToken,
  ZitadelRefreshToken,
  type ZitadelSealer,
  type ZitadelTokenRequest,
} from "../credential/credential.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import { type ZitadelResourceUrl, ZitadelScope } from "../identifier/identifier.ts";
import { base64Url, ZitadelJwt, type ZitadelSigner } from "../jose/jose.ts";
import { type ZitadelServerMetadata, boundedText } from "../metadata/metadata.ts";
import type { ZitadelCallOptions, ZitadelServices } from "../port/port.ts";

/**
 * One way to get a token.
 */
export interface ZitadelGrant {
  parameters(options?: ZitadelCallOptions): Promise<URLSearchParams>;
}

function params(
  values: Readonly<Record<string, string | undefined>>,
  scopes: readonly ZitadelScope[] = [],
  resources: readonly ZitadelResourceUrl[] = [],
): URLSearchParams {
  const out = new URLSearchParams();
  for (const [name, value] of Object.entries(values)) {
    if (value !== undefined) {
      out.set(name, value);
    }
  }
  if (scopes.length > 0) {
    out.set("scope", [...new Set(scopes.map(String))].join(" "));
  }
  for (const resource of resources) {
    out.append("resource", resource);
  }
  return out;
}

/**
 * The authorization code with its PKCE verifier, RFC 6749.
 *
 * @example
 * ```ts
 * const grant = new ZitadelCodeGrant({ code, redirectUrl, verifier });
 * ```
 */
export class ZitadelCodeGrant implements ZitadelGrant {
  readonly #options: {
    readonly code: string;
    readonly verifier: string;
    readonly redirectUrl: string;
    readonly resources?: readonly ZitadelResourceUrl[] | undefined;
  };

  constructor(options: {
    readonly code: string;
    readonly verifier: string;
    readonly redirectUrl: string;
    readonly resources?: readonly ZitadelResourceUrl[] | undefined;
  }) {
    this.#options = options;
  }

  async parameters(): Promise<URLSearchParams> {
    const { code, verifier, redirectUrl, resources } = this.#options;
    return params(
      {
        grant_type: "authorization_code",
        code,
        code_verifier: verifier,
        redirect_uri: redirectUrl,
      },
      [],
      resources,
    );
  }
}

/**
 * A refresh token, RFC 6749.
 *
 * @example
 * ```ts
 * const grant = new ZitadelRefreshGrant(refreshToken);
 * ```
 */
export class ZitadelRefreshGrant implements ZitadelGrant {
  readonly #token: ZitadelRefreshToken;
  readonly #scopes: readonly ZitadelScope[];
  readonly #resources: readonly ZitadelResourceUrl[];

  constructor(
    token: ZitadelRefreshToken,
    options: {
      readonly scopes?: readonly ZitadelScope[] | undefined;
      readonly resources?: readonly ZitadelResourceUrl[] | undefined;
    } = {},
  ) {
    this.#token = token;
    this.#scopes = options.scopes ?? [];
    this.#resources = options.resources ?? [];
  }

  async parameters(): Promise<URLSearchParams> {
    if (this.#token === undefined) {
      throw new ZitadelAuthError("login_required", { loginUrl: undefined });
    }
    return params(
      { grant_type: "refresh_token", refresh_token: this.#token.reveal() },
      this.#scopes,
      this.#resources,
    );
  }
}

/**
 * A token for the application itself, client credentials, RFC 6749.
 *
 * @example
 * ```ts
 * const grant = new ZitadelServiceGrant();
 * ```
 */
export class ZitadelServiceGrant implements ZitadelGrant {
  readonly #scopes: readonly ZitadelScope[];
  readonly #resources: readonly ZitadelResourceUrl[];

  constructor(
    options: {
      readonly scopes?: readonly ZitadelScope[] | undefined;
      readonly resources?: readonly ZitadelResourceUrl[] | undefined;
    } = {},
  ) {
    this.#scopes = options.scopes ?? [];
    this.#resources = options.resources ?? [];
  }

  async parameters(): Promise<URLSearchParams> {
    return params({ grant_type: "client_credentials" }, this.#scopes, this.#resources);
  }
}

/**
 * A signed JWT in place of a secret, RFC 7523. ZITADEL service accounts use it.
 *
 * @example
 * ```ts
 * const grant = new ZitadelAssertionGrant({ signer, subject, audience });
 * ```
 */
export class ZitadelAssertionGrant implements ZitadelGrant {
  readonly #options: ConstructorParameters<typeof ZitadelAssertionGrant>[0];

  constructor(options: {
    readonly signer: ZitadelSigner;
    /**
     * The service account.
     */
    readonly subject: string;
    /**
     * The issuer of the login server.
     */
    readonly audience: string;
    readonly scopes?: readonly ZitadelScope[] | undefined;
    readonly clock?: ZitadelServices["clock"] | undefined;
  }) {
    this.#options = options;
  }

  async parameters(options?: ZitadelCallOptions): Promise<URLSearchParams> {
    const { signer, subject, audience, scopes, clock } = this.#options;
    if (signer === undefined || !subject) {
      throw new ZitadelAuthError("config_invalid", { field: "assertion" });
    }
    const now = Math.floor((clock?.now() ?? new Date()).getTime() / 1000);
    const assertion = await new ZitadelJwt().sign(
      {
        iss: subject,
        sub: subject,
        aud: audience,
        iat: now,
        exp: now + 60,
        jti: crypto.randomUUID(),
      },
      signer,
      {},
      options,
    );
    return params({ grant_type: "urn:ietf:params:oauth:grant-type:jwt-bearer", assertion }, scopes);
  }
}

/**
 * The tokens of one answer.
 */
export interface ZitadelTokenSet {
  readonly accessToken: ZitadelAccessToken;
  /**
   * Absent if the server names no lifetime.
   */
  readonly expiresAt?: Date | undefined;
  readonly refreshToken?: ZitadelRefreshToken | undefined;
  readonly idToken?: ZitadelIdToken | undefined;
  readonly scopes: readonly ZitadelScope[];
}

/**
 * A token set as plain text, to seal it. The names are equal in all libraries.
 */
export interface ZitadelWireTokens {
  readonly access_token?: string | undefined;
  readonly expires_at?: number | undefined;
  readonly refresh_token?: string | undefined;
  readonly id_token?: string | undefined;
  readonly scopes?: readonly string[] | undefined;
}

/**
 * What one refresh token was spent for, in the form that all libraries share.
 */
interface WireRenewal {
  readonly RefreshToken: string;
  readonly Sets: Readonly<
    Record<
      string,
      {
        readonly AccessToken: string;
        readonly ExpiresAt: string;
        readonly IDToken: string;
        readonly Scopes: readonly string[] | null;
      }
    >
  >;
}

const noTime = "0001-01-01T00:00:00Z";

/**
 * The stored form of a token set.
 *
 * @example
 * ```ts
 * const wire = toWireTokens(tokens);
 * ```
 */
export function toWireTokens(set: ZitadelTokenSet): ZitadelWireTokens {
  return {
    access_token: set.accessToken.reveal(),
    expires_at: set.expiresAt && Math.floor(set.expiresAt.getTime() / 1000),
    refresh_token: set.refreshToken?.reveal(),
    id_token: set.idToken?.reveal(),
    ...(set.scopes.length > 0 && { scopes: set.scopes.map(String) }),
  };
}

/**
 * The token set of its stored form.
 *
 * @example
 * ```ts
 * const tokens = fromWireTokens(wire);
 * ```
 */
export function fromWireTokens(wire: ZitadelWireTokens): ZitadelTokenSet {
  return Object.freeze({
    accessToken: ZitadelAccessToken.from(wire.access_token ?? ""),
    expiresAt: wire.expires_at ? new Date(wire.expires_at * 1000) : undefined,
    refreshToken: wire.refresh_token ? ZitadelRefreshToken.from(wire.refresh_token) : undefined,
    idToken: wire.id_token ? ZitadelIdToken.from(wire.id_token) : undefined,
    scopes: Object.freeze((wire.scopes ?? []).map((scope) => ZitadelScope.from(scope))),
  });
}

/**
 * Sends a grant to the token address with the credential of the application.
 * It also asks about and cancels tokens.
 *
 * @example
 * ```ts
 * const tokens = await auth.tokenClient.request(grant);
 * ```
 */
export class ZitadelTokenClient {
  readonly #metadata: (options?: ZitadelCallOptions) => Promise<ZitadelServerMetadata>;
  readonly #credential: ZitadelCredential;
  readonly #services: ZitadelServices;
  readonly #clientId: ZitadelClientId | undefined;
  #dpop: ZitadelDPoPSender | undefined;
  // The last DPoP-Nonce of each endpoint.
  #nonces = new Map<string, string>();

  /**
   * The clock, the cache and the transport that the client uses.
   * @internal
   */
  get services(): ZitadelServices {
    return this.#services;
  }

  /**
   * A client that proves itself in another way.
   * @internal
   */
  withCredential(credential: ZitadelCredential): ZitadelTokenClient {
    const other = new ZitadelTokenClient({
      metadata: this.#metadata,
      credential,
      services: this.#services,
      clientId: this.#clientId,
    });
    other.#dpop = this.#dpop;
    other.#nonces = this.#nonces;
    return other;
  }

  /**
   * A client that binds its tokens to the key of the sender, RFC 9449.
   * @internal
   */
  withDpop(sender: ZitadelDPoPSender): ZitadelTokenClient {
    const other = this.withCredential(this.#credential);
    other.#dpop = sender;
    other.#nonces = new Map();
    return other;
  }

  constructor(options: {
    readonly metadata: (options?: ZitadelCallOptions) => Promise<ZitadelServerMetadata>;
    readonly credential: ZitadelCredential;
    readonly services: ZitadelServices;
    /**
     * For a credential that has no client ID of its own.
     */
    readonly clientId?: ZitadelClientId | undefined;
  }) {
    this.#clientId = options.clientId;
    this.#metadata = options.metadata;
    this.#credential = options.credential;
    this.#services = options.services;
  }

  /**
   * @throws ZitadelAuthError `server_refused` with the server error, or `server_unavailable`.
   */
  request(grant: ZitadelGrant, options?: ZitadelCallOptions): Promise<ZitadelTokenSet> {
    return observe(ZitadelAttributes.spanTokenRequest, {}, async (attributes) => {
      try {
        return await this.#request(grant, attributes, options);
      } catch (error) {
        if (ZitadelAuthError.is(error) && error.serverError !== undefined) {
          attributes[ZitadelAttributes.serverError] = error.serverError;
        }
        throw error;
      }
    });
  }

  async #request(
    grant: ZitadelGrant,
    attributes: Record<string, unknown>,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelTokenSet> {
    const metadata = await this.#metadata(options);
    const started = this.#services.clock.now().getTime();
    const parameters = await grant.parameters(options);
    attributes[ZitadelAttributes.grantType] = parameters.get("grant_type");
    Object.assign(attributes, server(metadata.issuer));
    const body = await this.#token(metadata, grant, parameters, options);
    const {
      access_token: access,
      expires_in: expires,
      refresh_token: refresh,
      id_token: id,
      scope,
      token_type: type,
    } = body;
    const wanted = this.#dpop === undefined ? "bearer" : "dpop";
    if (typeof access !== "string" || access === "" || String(type).toLowerCase() !== wanted) {
      // A bearer token is never used in the place of a bound one.
      if (this.#dpop !== undefined) {
        throw new ZitadelAuthError("proof_invalid", {}, { standard: "RFC 9449" });
      }
      throw new ZitadelAuthError("token_invalid", {});
    }
    const seconds = Number(expires);
    return Object.freeze({
      accessToken: ZitadelAccessToken.from(access),
      expiresAt:
        Number.isFinite(seconds) && expires !== undefined
          ? new Date(started + seconds * 1000)
          : undefined,
      refreshToken:
        typeof refresh === "string" && refresh ? ZitadelRefreshToken.from(refresh) : undefined,
      idToken: typeof id === "string" && id ? ZitadelIdToken.from(id) : undefined,
      scopes: Object.freeze(
        typeof scope === "string"
          ? scope
              .split(" ")
              .filter(Boolean)
              .map((one) => ZitadelScope.from(one))
          : [],
      ),
    });
  }

  async #token(
    metadata: ZitadelServerMetadata,
    grant: ZitadelGrant,
    parameters: URLSearchParams,
    options: ZitadelCallOptions | undefined,
  ): Promise<Record<string, unknown>> {
    const dpop = this.#dpop;
    // A server without DPoP would give a bearer token.
    if (
      dpop !== undefined &&
      !metadata.dpopSigningAlgValuesSupported?.includes(await dpop.algorithm())
    ) {
      throw new ZitadelAuthError("server_refused", {}, { standard: "RFC 9449" });
    }
    return this.#send(metadata.tokenEndpoint, parameters, options, false, () =>
      grant.parameters(options),
    );
  }

  /**
   * Asks whether a token is valid, RFC 7662.
   */
  async introspect(
    token: ZitadelAccessToken,
    options?: ZitadelCallOptions,
  ): Promise<Readonly<Record<string, unknown>>> {
    const { introspectionEndpoint } = await this.#metadata(options);
    if (introspectionEndpoint === undefined) {
      throw new ZitadelAuthError("server_refused", {});
    }
    return this.#send(introspectionEndpoint, params({ token: token.reveal() }), options);
  }

  /**
   * Cancels a token, RFC 7009. An unknown token succeeds too.
   */
  async revoke(
    token: ZitadelRefreshToken | ZitadelAccessToken,
    options?: ZitadelCallOptions,
  ): Promise<void> {
    const { revocationEndpoint } = await this.#metadata(options);
    if (revocationEndpoint === undefined) {
      throw new ZitadelAuthError("server_refused", {});
    }
    const hint = token instanceof ZitadelRefreshToken ? "refresh_token" : "access_token";
    await this.#send(
      revocationEndpoint,
      params({ token: token.reveal(), token_type_hint: hint }),
      options,
      true,
    );
  }

  async #send(
    url: string,
    body: URLSearchParams,
    options: ZitadelCallOptions | undefined,
    empty = false,
    again: () => Promise<URLSearchParams> = async () => body,
  ): Promise<Record<string, unknown>> {
    const before = this.#nonces.get(url);
    try {
      return await this.#attempt(url, body, options, empty);
    } catch (error) {
      const asked =
        ZitadelAuthError.is(error) &&
        error.serverError === "use_dpop_nonce" &&
        this.#nonces.get(url) !== before;
      if (!asked) {
        throw error;
      }
      return this.#attempt(url, await again(), options, empty);
    }
  }

  async #attempt(
    url: string,
    body: URLSearchParams,
    options: ZitadelCallOptions | undefined,
    empty: boolean,
  ): Promise<Record<string, unknown>> {
    const dpop = this.#dpop;
    const initial: ZitadelTokenRequest = {
      url,
      headers: { accept: "application/json", "content-type": "application/x-www-form-urlencoded" },
      body,
      issuer: (await this.#metadata(options)).issuer,
      clientId: this.#clientId,
    };
    const request = await this.#credential.authenticate(initial, options);
    let headers = request.headers;
    if (dpop !== undefined) {
      const proven = await dpop.prove(
        new Request(request.url, { method: "POST" }),
        undefined,
        this.#nonces.get(url),
        options,
      );
      headers = { ...headers, dpop: proven.headers.get("dpop") as string };
    }
    const timeout = AbortSignal.timeout(this.#services.timeoutMs);
    let response: Response;
    let text: string;
    try {
      response = await this.#services.fetch(request.url, {
        method: "POST",
        headers,
        body: request.body.toString(),
        redirect: "error",
        signal: options?.signal ? AbortSignal.any([options.signal, timeout]) : timeout,
      });
      text = await boundedText(response);
    } catch (cause) {
      options?.signal?.throwIfAborted();
      throw new ZitadelAuthError("server_unavailable", {}, { cause });
    }
    const nonce = dpop && response.headers.get("dpop-nonce");
    if (nonce) {
      this.#nonces.set(url, nonce);
    }
    let parsed: Record<string, unknown> | undefined;
    try {
      const value: unknown = JSON.parse(text);
      parsed =
        typeof value === "object" && value !== null
          ? (value as Record<string, unknown>)
          : undefined;
    } catch {
      parsed = undefined;
    }
    if (response.ok && (parsed !== undefined || empty)) {
      return parsed ?? {};
    }
    const consent = parsed?.error === "consent_required";
    const consentUrl = parsed?.consent_url;
    const consentCause = parsed?.cause;
    const info = {
      serverError: typeof parsed?.error === "string" ? parsed.error : undefined,
      serverDescription:
        typeof parsed?.error_description === "string" ? parsed.error_description : undefined,
      consentUrl: consent && typeof consentUrl === "string" ? consentUrl : undefined,
      consentCause: consent && typeof consentCause === "string" ? consentCause : undefined,
    };
    const down = response.status >= 500 || response.status === 429 || response.ok;
    throw new ZitadelAuthError(down ? "server_unavailable" : "server_refused", {}, info);
  }
}

/**
 * Cancels tokens, RFC 7009, for code that needs nothing else of the client.
 *
 * @example
 * ```ts
 * await new ZitadelRevocation(client).revoke(refreshToken);
 * ```
 */
export class ZitadelRevocation {
  readonly #client: ZitadelTokenClient;

  constructor(client: ZitadelTokenClient) {
    this.#client = client;
  }

  /**
   * Cancels an access or refresh token. A second call succeeds.
   */
  revoke(
    token: ZitadelRefreshToken | ZitadelAccessToken,
    options?: ZitadelCallOptions,
  ): Promise<void> {
    return this.#client.revoke(token, options);
  }
}

/**
 * Renews a token set, one renewal at a time for one refresh token.
 *
 * @example
 * ```ts
 * const tokens = await renewer.renew(session.tokens);
 * ```
 */
export class ZitadelTokenRenewer {
  readonly #client: ZitadelTokenClient;
  readonly #sealer: ZitadelSealer;
  readonly #services: ZitadelServices;
  readonly #running = new Map<string, Promise<ZitadelTokenSet>>();

  constructor(client: ZitadelTokenClient, sealer: ZitadelSealer, services: ZitadelServices) {
    this.#client = client;
    this.#sealer = sealer;
    this.#services = services;
  }

  /**
   * The new tokens. A renewal that started finishes, also when the caller stops
   * waiting, and its sealed result stays in the cache for 60 seconds. A refresh
   * token works once, so all resources of one token share one lock.
   *
   * @throws ZitadelAuthError `renewal_refused` or `server_unavailable`.
   */
  async renew(
    set: ZitadelTokenSet,
    options: ZitadelCallOptions & { readonly resource?: ZitadelResourceUrl | undefined } = {},
  ): Promise<ZitadelTokenSet> {
    const refresh = set.refreshToken;
    if (refresh === undefined) {
      throw new ZitadelAuthError("renewal_refused", {});
    }
    const { signal, resource } = options;
    signal?.throwIfAborted();
    const digest = await crypto.subtle.digest(
      "SHA-256",
      new TextEncoder().encode(refresh.reveal()),
    );
    const key = `zitadel:renewal:${base64Url(new Uint8Array(digest))}`;
    const job = `${key} ${resource ?? ""}`;
    let work = this.#running.get(job);
    if (work === undefined) {
      work = observe(ZitadelAttributes.spanSessionRenew, {}, async (attributes) => {
        try {
          const next = await this.#renew(key, set, refresh, resource);
          attributes[ZitadelAttributes.renewalResult] = "renewed";
          return next;
        } catch (error) {
          attributes[ZitadelAttributes.renewalResult] = ZitadelAuthError.is(
            error,
            "renewal_refused",
          )
            ? "refused"
            : "temporary_failure";
          throw error;
        }
      }).finally(() => this.#running.delete(job));
      this.#running.set(job, work);
      this.#services.waitUntil?.(work.catch(() => undefined));
    }
    return signal ? abortable(work, signal) : work;
  }

  async #renew(
    key: string,
    old: ZitadelTokenSet,
    refresh: ZitadelRefreshToken,
    resource: ZitadelResourceUrl | undefined,
  ): Promise<ZitadelTokenSet> {
    const seconds = Math.ceil(this.#services.timeoutMs / 1000);
    const slot = resource ?? "";
    return this.#services.locker.withLock(
      key,
      async () => {
        const cached = await this.#cached(key);
        const found = cached?.[slot];
        if (found !== undefined) {
          return found;
        }
        // Another resource has used the token already, so its successor is next.
        const current = Object.values(cached ?? {}).at(-1)?.refreshToken ?? refresh;
        let next: ZitadelTokenSet;
        try {
          next = await this.#client.request(
            new ZitadelRefreshGrant(
              current,
              resource === undefined ? {} : { resources: [resource] },
            ),
          );
        } catch (error) {
          if (
            ZitadelAuthError.is(error, "server_refused") &&
            (error.serverError === "invalid_grant" || error.serverError === "invalid_request")
          ) {
            // Another server can have used the token at the same moment.
            const other = (await this.#cached(key))?.[slot];
            if (other !== undefined) {
              return other;
            }
            throw new ZitadelAuthError("renewal_refused", {}, { cause: error });
          }
          throw error;
        }
        const full = Object.freeze({
          ...next,
          refreshToken: next.refreshToken ?? current,
          idToken: next.idToken ?? old.idToken,
          scopes: next.scopes.length > 0 ? next.scopes : old.scopes,
        });
        // The refresh token is spent, so a failing cache must not lose the new one.
        const sets = { ...cached, [slot]: full };
        await this.#remember(key, sets, full.refreshToken).catch(() => undefined);
        if (current !== refresh) {
          // Also under the token that was spent now, for a session that holds it.
          const digest = await crypto.subtle.digest(
            "SHA-256",
            new TextEncoder().encode(current.reveal()),
          );
          await this.#remember(
            `zitadel:renewal:${base64Url(new Uint8Array(digest))}`,
            sets,
            full.refreshToken,
          ).catch(() => undefined);
        }
        return full;
      },
      { leaseSeconds: seconds * 2, waitSeconds: seconds * 2 },
    );
  }

  async #remember(
    key: string,
    sets: Readonly<Record<string, ZitadelTokenSet>>,
    latest: ZitadelRefreshToken,
  ): Promise<void> {
    const renewal: WireRenewal = {
      RefreshToken: latest.reveal(),
      Sets: Object.fromEntries(
        Object.entries(sets).map(([slot, set]) => [
          slot,
          {
            AccessToken: set.accessToken.reveal(),
            ExpiresAt: set.expiresAt?.toISOString() ?? noTime,
            IDToken: set.idToken?.reveal() ?? "",
            Scopes: set.scopes.length > 0 ? set.scopes.map(String) : null,
          },
        ]),
      ),
    };
    const sealed = await this.#sealer.seal("renewal", JSON.stringify(renewal));
    await this.#services.cache.put(key, sealed, 60);
  }

  async #cached(key: string): Promise<Readonly<Record<string, ZitadelTokenSet>> | undefined> {
    const sealed = await this.#services.cache.get(key).catch(() => undefined);
    const plain = sealed === undefined ? undefined : await this.#sealer.open("renewal", sealed);
    if (plain === undefined) {
      return undefined;
    }
    const renewal = JSON.parse(plain) as WireRenewal;
    return Object.fromEntries(
      Object.entries(renewal.Sets ?? {}).map(([slot, set]) => [
        slot,
        fromWireTokens({
          access_token: set.AccessToken,
          expires_at: set.ExpiresAt.startsWith("0001-")
            ? undefined
            : Math.floor(Date.parse(set.ExpiresAt) / 1000),
          refresh_token: renewal.RefreshToken,
          id_token: set.IDToken,
          scopes: set.Scopes ?? undefined,
        }),
      ]),
    );
  }
}

function abortable<T>(work: Promise<T>, signal: AbortSignal): Promise<T> {
  return new Promise((resolve, reject) => {
    const stop = (): void => reject(signal.reason);
    signal.addEventListener("abort", stop, { once: true });
    work.then(resolve, reject).finally(() => signal.removeEventListener("abort", stop));
  });
}
