import { withoutDefaultPort, isLoopback } from "../identifier/identifier.ts";
import { type ZitadelAuth, warn } from "../auth.ts";
import {
  randomValue,
  ZitadelIssuerStep,
  ZitadelPkceStep,
  ZitadelStateStep,
} from "../authorize/authorize.ts";
import { ZitadelSealer, ZitadelSecret } from "../credential/credential.ts";
import { ZitadelAuthError, ZitadelChallenge } from "../failure/failure.ts";
import {
  ZitadelCodeGrant,
  ZitadelRefreshGrant,
  ZitadelServiceGrant,
  ZitadelTokenClient,
  type ZitadelTokenSet,
} from "../grant/grant.ts";
import { ZitadelRefreshToken } from "../credential/credential.ts";
import {
  ZitadelClientId,
  type ZitadelIssuer,
  type ZitadelResourceUrl,
  type ZitadelScope,
} from "../identifier/identifier.ts";
import { base64Url } from "../jose/jose.ts";
import { parseServerMetadata, type ZitadelServerMetadata } from "../metadata/metadata.ts";
import { checkedFetch, isPrivateAddress, resolveHost } from "../node/address-resolver.ts";
import type { ZitadelCallOptions, ZitadelServices } from "../port/port.ts";
import {
  ZitadelFixedRegistration,
  type ZitadelRegisteredClient,
  type ZitadelRegistration,
} from "./registration.ts";
import { ZitadelMemoryTokenStore, putOwned, type ZitadelTokenStore } from "./store.ts";

/**
 * What is stored for one owner and server, and for one login attempt. All
 * libraries share this form.
 */
interface Stored {
  readonly owner: string;
  readonly server: string;
  readonly issuer: string;
  readonly clientId: string;
  readonly scopes?: readonly string[] | undefined;
  readonly verifier?: string | undefined;
  readonly access?: string | undefined;
  readonly refresh?: string | undefined;
  readonly expires?: number | undefined;
  readonly stepUps?: number | undefined;
}

const attemptSeconds = 600;
const recordSeconds = 30 * 86_400;
// The starts of the scopes with a meaning of ZITADEL: the urn scopes of v4, and
// the team and identity provider scopes of v5.
const reservedScopes = ["urn:zitadel:", "team:", "idp:"];

/**
 * The form of a server address in the keys of the store.
 */
function canonical(server: string): string {
  const url = new URL(server);
  return `${url.origin}${url.pathname.replace(/\/$/, "")}${url.search}`;
}

type Discovered = ZitadelServerMetadata & {
  readonly scopesSupported: readonly string[];
};

/**
 * The options of a {@link ZitadelMcpClient}.
 */
export interface ZitadelMcpClientOptions {
  /**
   * Tried in this order. Default: the client ID of the application at its own issuer,
   * for the servers of `appClientServers` only.
   */
  readonly registrations?: readonly ZitadelRegistration[] | undefined;
  /**
   * The origins of the MCP servers, such as `https://mcp.example.com`, that get
   * the client ID and credential of the application. `http` is accepted on the
   * own machine only. Default: none. It does not apply to `registrations`.
   */
  readonly appClientServers?: readonly string[] | undefined;
  /**
   * Keeps the tokens. A store of your own needs the `secrets` of the
   * configuration, which seal its values. Default: the memory of the process.
   */
  readonly store?: ZitadelTokenStore | undefined;
  readonly redirectUrl?: string | undefined;
  /**
   * Extra scopes of every login.
   */
  readonly scopes?: readonly ZitadelScope[] | undefined;
  /**
   * The scopes that are accepted from the server, such as the ones that its
   * metadata and its challenges name. Default: every scope but the reserved
   * `urn:zitadel:`, `team:` and `idp:` ones. Only these are accepted when it is set, also a
   * reserved one, and an empty list accepts none. It does not limit `scopes`.
   */
  readonly serverScopes?: readonly ZitadelScope[] | undefined;
  /**
   * Default: every https issuer with a public address.
   */
  readonly allowedIssuers?: readonly ZitadelIssuer[] | undefined;
  /**
   * New logins after `insufficient_scope`. Default 2.
   */
  readonly maxStepUps?: number | undefined;
}

// The origin of an entry of `appClientServers`, which names nothing but a server.
function serverOrigin(entry: string): string {
  const url = URL.parse(entry);
  const local = url !== null && isLoopback(url.hostname);
  if (
    url === null ||
    !(url.protocol === "https:" || (url.protocol === "http:" && local)) ||
    url.pathname !== "/" ||
    url.username !== "" ||
    url.password !== "" ||
    /[?#*]/.test(entry)
  ) {
    throw new ZitadelAuthError("config_invalid", { field: "appClientServers" });
  }
  return url.origin;
}

/**
 * Connects to protected MCP servers that are not known in advance.
 *
 * @example
 * ```ts
 * const client = new ZitadelMcpClient(auth, {
 *   store,
 *   appClientServers: ["https://mcp.example.com"],
 * });
 * const mcpFetch = await client.connect(server, { owner: userId });
 * ```
 */
export class ZitadelMcpClient {
  readonly #auth: ZitadelAuth;
  readonly #options: ZitadelMcpClientOptions;
  readonly #store: ZitadelTokenStore;
  readonly #redirectUrl: string;
  readonly #registrations: readonly ZitadelRegistration[];
  readonly #appClientServers: ReadonlySet<string>;
  readonly #sealer: ZitadelSealer;
  readonly #services: ZitadelServices;

  /**
   * @throws ZitadelAuthError `config_invalid`
   */
  constructor(auth: ZitadelAuth, options: ZitadelMcpClientOptions = {}) {
    const redirectUrl = options.redirectUrl ?? auth.config.redirectUrl;
    const url = URL.parse(redirectUrl ?? "");
    const local = url !== null && isLoopback(url.hostname);
    const refused = url === null || (url.protocol !== "https:" && !local);
    if (redirectUrl === undefined || refused || redirectUrl.includes("#")) {
      throw new ZitadelAuthError("config_invalid", { field: "redirectUrl" });
    }
    if (options.registrations?.length === 0) {
      throw new ZitadelAuthError("config_invalid", { field: "registrations" });
    }
    this.#appClientServers = new Set((options.appClientServers ?? []).map(serverOrigin));
    if (options.store === undefined) {
      warn(new ZitadelAuthError("config_invalid", { field: "store" }));
    } else if (
      !auth.config.secrets?.length &&
      !(options.store instanceof ZitadelMemoryTokenStore)
    ) {
      // Nobody else could open what this process seals with its own key.
      throw new ZitadelAuthError("config_invalid", { field: "secrets" });
    }
    this.#auth = auth;
    this.#options = options;
    this.#redirectUrl = redirectUrl;
    this.#store = options.store ?? new ZitadelMemoryTokenStore({ clock: auth.services.clock });
    const { config } = auth;
    this.#registrations = options.registrations ?? [
      new ZitadelFixedRegistration({
        issuer: config.issuer,
        clientId: ZitadelClientId.from(config.clientId ?? ""),
        credential: auth.credential,
      }),
    ];
    // Without secrets the stored values are sealed with a key of this process.
    this.#sealer = new ZitadelSealer(
      config.secrets ?? [ZitadelSecret.from(base64Url(crypto.getRandomValues(new Uint8Array(32))))],
    );
    this.#services = { ...auth.services, fetch: (input, init) => this.#guarded(input, init) };
  }

  /**
   * A `fetch` for the MCP SDK that carries the token of the owner.
   *
   * @throws ZitadelAuthError `login_required` with `loginUrl` if the owner has
   * to log in first.
   */
  async connect(
    server: ZitadelResourceUrl,
    options: ZitadelCallOptions & { readonly owner: string },
  ): Promise<typeof fetch> {
    const { owner } = options;
    if (!owner) {
      throw new ZitadelAuthError("config_invalid", { field: "owner" });
    }
    this.#address(server);
    if ((await this.#grant(server, owner)) === undefined) {
      const challenge = await this.#probe(server, options);
      await this.#login(server, owner, challenge, {}, options);
    }
    return (input, init) => this.#call(server, owner, new Request(input, init));
  }

  /**
   * A `fetch` with a token without a user, from the client credentials grant.
   *
   * @throws ZitadelAuthError `config_invalid`
   */
  async connectService(
    server: ZitadelResourceUrl,
    options: ZitadelCallOptions = {},
  ): Promise<typeof fetch> {
    const address = this.#address(server);
    // The server and its login server are read now, so that a wrong address fails here.
    let held: { token: string; until: number } | undefined;
    let found = await this.#resource(server, await this.#probe(server, options), options);
    const token = async (rejected: string | undefined, signal: AbortSignal): Promise<string> => {
      const soon = this.#services.clock.now().getTime() / 1000 + 30;
      if (held !== undefined && held.token !== rejected && held.until > soon) {
        return held.token;
      }
      found = await this.#resource(server, undefined, { signal });
      const { tokens } = await this.#tokenClient(found.issuer, server, { signal });
      const set = await tokens.request(
        new ZitadelServiceGrant({
          scopes: [
            ...(this.#fromServer(found.scopes) as unknown as readonly ZitadelScope[]),
            ...(this.#options.scopes ?? []),
          ],
          resources: [server],
        }),
        { signal },
      );
      held = {
        token: set.accessToken.reveal(),
        until: (set.expiresAt?.getTime() ?? 0) / 1000,
      };
      return held.token;
    };
    return async (input, init) => {
      const request = new Request(input, init);
      const target = this.#covered(address, request);
      const send = async (access: string): Promise<Response> => {
        const copy = request.clone();
        copy.headers.set("authorization", `Bearer ${access}`);
        return this.#guarded(copy, undefined, target);
      };
      const first = await token(undefined, request.signal);
      let response = await send(first);
      const header = response.headers.get("www-authenticate");
      const error = header === null ? undefined : ZitadelChallenge.parse(header)?.error;
      if (response.status === 401 && error === "invalid_token") {
        response = await send(await token(first, request.signal));
      } else if (error === "insufficient_scope" || error === "insufficient_user_authentication") {
        throw new ZitadelAuthError("permission_missing", {});
      }
      return response;
    };
  }

  #address(server: ZitadelResourceUrl): URL {
    const address = URL.parse(server);
    const local = address !== null && this.#allowedPrivate(address.hostname);
    if (address === null || address.hash !== "" || (address.protocol !== "https:" && !local)) {
      throw new ZitadelAuthError("config_invalid", { field: "server" });
    }
    return address;
  }

  /**
   * The origin of the server, for a request that is under its address. The
   * token goes only to the server that it is for.
   */
  #covered(base: URL, request: Request): string {
    const target = new URL(request.url);
    // A server can decode an encoded slash and then leave the path. The dot
    // segments without one are resolved by now.
    const under =
      target.origin === base.origin &&
      !/%2f|%5c/i.test(target.pathname) &&
      (target.pathname === base.pathname ||
        target.pathname.startsWith(`${base.pathname.replace(/\/$/, "")}/`));
    if (!under) {
      throw new ZitadelAuthError("config_invalid", { field: "url" });
    }
    return base.origin;
  }

  /**
   * Completes a login from the request at the redirect address.
   *
   * @throws ZitadelAuthError `callback_invalid`, `issuer_mismatch` or `login_refused`.
   */
  async finish(
    request: Request,
    options: ZitadelCallOptions & { readonly owner: string },
  ): Promise<ZitadelResourceUrl> {
    const params = new URL(request.url).searchParams;
    const state = params.get("state");
    const attempt = state
      ? await this.#open(await this.#store.take(await this.#key("attempt", state)))
      : undefined;
    // The owner check stops a login that an attacker started for a victim.
    if (attempt?.verifier === undefined || attempt.owner !== options.owner || state === null) {
      throw new ZitadelAuthError("callback_invalid", {});
    }
    const metadata = await this.#discover(attempt.issuer, options);
    const answer = {
      params,
      state,
      nonce: "",
      verifier: attempt.verifier,
      issuer: attempt.issuer,
      issuerRequired: metadata.authorizationResponseIssParameterSupported ?? false,
    };
    await new ZitadelStateStep().accept(answer);
    await new ZitadelIssuerStep().accept(answer);
    const code = params.get("code");
    if (params.has("error")) {
      throw new ZitadelAuthError("login_refused", {});
    }
    if (!code) {
      throw new ZitadelAuthError("callback_invalid", {});
    }
    const server = attempt.server as ZitadelResourceUrl;
    const { clientId, tokens: client } = await this.#tokenClient(attempt.issuer, server, options);
    // A code goes only to the client that asked for it.
    if (clientId !== attempt.clientId) {
      throw new ZitadelAuthError("callback_invalid", {});
    }
    const set = await client.request(
      new ZitadelCodeGrant({
        code,
        verifier: attempt.verifier,
        redirectUrl: this.#redirectUrl,
        resources: [server],
      }),
      options,
    );
    // A renewal that runs now must not replace the new login.
    await this.#locked(server, attempt.owner, options, () =>
      this.#save({ ...attempt, verifier: undefined }, set),
    );
    return server;
  }

  /**
   * `fetch` for addresses that a remote document named. It follows no redirect.
   */
  readonly #guarded = async (
    input: string | URL | Request,
    init?: RequestInit,
    named?: string,
  ): Promise<Response> => {
    const request = new Request(input, init);
    const url = new URL(request.url);
    const manual = new Request(request, { redirect: "manual" });
    if (this.#allowedPrivate(url.hostname)) {
      return this.#auth.services.fetch(manual);
    }
    const host = url.hostname.replace(/^\[|\]$/g, "");
    const literal = /^[\d.]+$/.test(host) || host.includes(":");
    if (url.protocol !== "https:" || host === "localhost" || (literal && isPrivateAddress(host))) {
      throw new ZitadelAuthError("server_refused", {});
    }
    // The own transport is checked while it connects.
    const checked = this.#auth.options.fetch === undefined ? checkedFetch() : undefined;
    if (checked !== undefined) {
      return checked(manual);
    }
    // A transport of the application connects on its own, so the name is checked first.
    // A name that does not resolve is refused, not trusted.
    let addresses: readonly string[] | undefined = [];
    if (!literal) {
      try {
        addresses = await resolveHost(host);
      } catch {
        throw new ZitadelAuthError("server_refused", {});
      }
    }
    if (addresses?.some(isPrivateAddress)) {
      throw new ZitadelAuthError("server_refused", {});
    }
    // An address that a remote document named, and that nothing checked, gets no secret.
    if (addresses === undefined && url.origin !== named) {
      manual.headers.delete("authorization");
    }
    return this.#auth.services.fetch(manual);
  };

  #allowedPrivate(host: string): boolean {
    return this.#auth.options.allowedPrivateHosts?.includes(host) ?? false;
  }

  async #json(
    url: string,
    options: ZitadelCallOptions,
  ): Promise<Record<string, unknown> | undefined> {
    let response: Response;
    try {
      const timeout = AbortSignal.timeout(this.#services.timeoutMs);
      const signal = options.signal ? AbortSignal.any([options.signal, timeout]) : timeout;
      response = await this.#guarded(url, { signal, headers: { accept: "application/json" } });
    } catch (cause) {
      throw ZitadelAuthError.is(cause)
        ? cause
        : new ZitadelAuthError("server_unavailable", {}, { cause });
    }
    if (!response.ok) {
      await response.body?.cancel();
      return undefined;
    }
    let size = 0;
    const chunks: Uint8Array[] = [];
    for await (const chunk of response.body ?? []) {
      size += chunk.byteLength;
      if (size > 1024 * 1024) {
        throw new ZitadelAuthError("server_refused", {});
      }
      chunks.push(chunk);
    }
    try {
      return JSON.parse(await new Blob(chunks as Uint8Array<ArrayBuffer>[]).text()) as Record<
        string,
        unknown
      >;
    } catch {
      return undefined;
    }
  }

  async #discover(issuer: string, options: ZitadelCallOptions): Promise<Discovered> {
    const { origin, pathname } = new URL(issuer);
    const path = pathname.replace(/\/$/, "");
    const names = ["oauth-authorization-server", "openid-configuration"];
    const urls = names.map((name) => `${origin}/.well-known/${name}${path}`);
    if (path !== "") {
      urls.push(`${origin}${path}/.well-known/openid-configuration`);
    }
    for (const url of urls) {
      const document = await this.#json(url, options);
      if (document !== undefined) {
        const methods = document.code_challenge_methods_supported;
        if (!Array.isArray(methods) || !methods.includes("S256")) {
          break;
        }
        return {
          ...parseServerMetadata(document, issuer),
          scopesSupported: (document.scopes_supported as string[] | undefined) ?? [],
        };
      }
    }
    throw new ZitadelAuthError("server_refused", {});
  }

  async #client(
    metadata: Discovered,
    server: string,
    options: ZitadelCallOptions,
  ): Promise<ZitadelRegisteredClient> {
    // The own client is only for a server that the developer listed.
    const applies =
      this.#options.registrations !== undefined ||
      this.#appClientServers.has(new URL(server).origin);
    for (const registration of applies ? this.#registrations : []) {
      const found = await registration.client(metadata, options);
      if (found !== undefined) {
        return found;
      }
    }
    throw new ZitadelAuthError("server_refused", {});
  }

  async #tokenClient(
    issuer: string,
    server: string,
    options: ZitadelCallOptions,
  ): Promise<{ clientId: string; tokens: ZitadelTokenClient }> {
    const metadata = await this.#discover(issuer, options);
    const { clientId, credential } = await this.#client(metadata, server, options);
    return {
      clientId,
      tokens: new ZitadelTokenClient({
        metadata: async () => metadata,
        credential,
        services: this.#services,
        clientId: clientId as ZitadelClientId,
      }),
    };
  }

  /**
   * The challenge of a request without a token.
   */
  async #probe(server: string, options: ZitadelCallOptions): Promise<ZitadelChallenge | undefined> {
    const timeout = AbortSignal.timeout(this.#services.timeoutMs);
    const signal = options.signal ? AbortSignal.any([options.signal, timeout]) : timeout;
    let response: Response;
    try {
      response = await this.#guarded(server, { method: "GET", signal });
    } catch (cause) {
      throw ZitadelAuthError.is(cause)
        ? cause
        : new ZitadelAuthError("server_unavailable", {}, { cause });
    }
    await response.body?.cancel();
    const header = response.headers.get("www-authenticate");
    return header === null ? undefined : ZitadelChallenge.parse(header);
  }

  /**
   * The login server and the scopes of the protected resource, RFC 9728.
   */
  async #resource(
    server: string,
    challenge: ZitadelChallenge | undefined,
    options: ZitadelCallOptions,
  ): Promise<{ issuer: string; scopes: readonly string[] }> {
    const { origin, pathname } = new URL(server);
    const known = `${origin}/.well-known/oauth-protected-resource`;
    const named = challenge?.resourceMetadata;
    const lookups = named
      ? [[named, server]]
      : [
          [`${known}${pathname === "/" ? "" : pathname}`, server],
          [known, origin],
        ];
    for (const [url, expected] of lookups as [string, string][]) {
      const document = await this.#json(url, options);
      if (document === undefined) {
        continue;
      }
      // A server can write the default port, which names the same address.
      if (
        typeof document.resource !== "string" ||
        withoutDefaultPort(document.resource) !== withoutDefaultPort(expected)
      ) {
        break;
      }
      const issuers = (document.authorization_servers as string[] | undefined) ?? [];
      const allowed = this.#options.allowedIssuers as readonly string[] | undefined;
      const issuer = issuers.find((one) => allowed === undefined || allowed.includes(one));
      if (issuer === undefined) {
        throw new ZitadelAuthError("issuer_not_allowed", {});
      }
      return { issuer, scopes: (document.scopes_supported as string[] | undefined) ?? [] };
    }
    throw new ZitadelAuthError("server_refused", {});
  }

  // The scopes that a remote server named, without the ones that it must not get.
  #fromServer(...lists: readonly unknown[]): string[] {
    const accepted = this.#options.serverScopes?.map(String);
    return lists
      .flatMap((list): unknown[] => (Array.isArray(list) ? list : []))
      .flatMap((entry) => (typeof entry === "string" ? entry.split(/\s+/) : []))
      .filter(
        (scope) =>
          scope !== "" &&
          (accepted?.includes(scope) ??
            !reservedScopes.some((start) => scope.toLowerCase().startsWith(start))),
      );
  }

  /**
   * Records an attempt and throws `login_required` with the address of the login page.
   */
  async #login(
    server: string,
    owner: string,
    challenge: ZitadelChallenge | undefined,
    earlier: {
      readonly scopes?: readonly string[] | undefined;
      readonly stepUps?: number | undefined;
    },
    options: ZitadelCallOptions,
  ): Promise<never> {
    const resource = await this.#resource(server, challenge, options);
    const metadata = await this.#discover(resource.issuer, options);
    if (metadata.authorizationEndpoint === undefined) {
      throw new ZitadelAuthError("server_refused", {});
    }
    const { clientId } = await this.#client(metadata, server, options);
    const asked = challenge?.scope ?? resource.scopes;
    const scopes = [
      ...new Set([
        // Stored scopes are filtered too: an older grant can hold any.
        ...this.#fromServer(earlier.scopes, asked),
        ...(this.#options.scopes ?? []).map(String),
        ...(metadata.scopesSupported.includes("offline_access") ? ["offline_access"] : []),
      ]),
    ];
    let request = await new ZitadelStateStep(this.#services.random).prepare({
      params: new URLSearchParams(),
    });
    request = await new ZitadelPkceStep(this.#services.random).prepare(request);
    const state = request.state ?? randomValue(this.#services.random);
    request.params.delete("nonce");
    const attempt: Stored = {
      owner,
      server,
      issuer: resource.issuer,
      clientId,
      scopes,
      verifier: request.verifier as string,
      stepUps: earlier.stepUps,
    };
    await this.#keep(owner, await this.#key("attempt", state), attempt, attemptSeconds);
    const url = new URL(metadata.authorizationEndpoint);
    const values = {
      ...Object.fromEntries(request.params),
      response_type: "code",
      client_id: clientId,
      redirect_uri: this.#redirectUrl,
      resource: server,
      ...(scopes.length > 0 && { scope: scopes.join(" ") }),
      ...(challenge?.acrValues && { acr_values: challenge.acrValues.join(" ") }),
      ...(challenge?.maxAgeSeconds !== undefined && { max_age: String(challenge.maxAgeSeconds) }),
    };
    for (const [name, value] of Object.entries(values)) {
      url.searchParams.set(name, value);
    }
    throw new ZitadelAuthError("login_required", { loginUrl: url });
  }

  async #call(server: ZitadelResourceUrl, owner: string, request: Request): Promise<Response> {
    const origin = this.#covered(new URL(server), request);
    const options = { signal: request.signal };
    const send = async (grant: Stored): Promise<Response> => {
      const copy = request.clone();
      copy.headers.set("authorization", `Bearer ${grant.access}`);
      return this.#guarded(copy, undefined, origin);
    };
    let grant = await this.#grant(server, owner);
    if (grant === undefined) {
      return this.#login(server, owner, undefined, {}, options);
    }
    const soon = this.#services.clock.now().getTime() / 1000 + 30;
    if (grant.expires !== undefined && grant.expires <= soon) {
      grant = await this.#renew(server, owner, grant, options);
    }
    let response = await send(grant);
    const header = response.headers.get("www-authenticate");
    const challenge = header === null ? undefined : ZitadelChallenge.parse(header);
    const error = challenge?.error;
    if (response.status === 401 && error === "invalid_token") {
      grant = await this.#renew(server, owner, grant, options);
      response = await send(grant);
    } else if (response.status === 403 && error === "insufficient_scope") {
      const stepUps = (grant.stepUps ?? 0) + 1;
      if (stepUps > (this.#options.maxStepUps ?? 2)) {
        throw new ZitadelAuthError("permission_missing", {});
      }
      // Counted also when the user never finishes the new login.
      await this.#count(server, owner, stepUps);
      return this.#login(server, owner, challenge, { scopes: grant.scopes, stepUps }, options);
    } else if (response.status === 401 && error === "insufficient_user_authentication") {
      return this.#login(server, owner, challenge, grant, options);
    } else if (response.ok && grant.stepUps) {
      await this.#count(server, owner, undefined);
    }
    return response;
  }

  /**
   * One change at a time of the stored token of an owner and server.
   */
  async #locked<T>(
    server: string,
    owner: string,
    options: ZitadelCallOptions,
    work: () => Promise<T>,
  ): Promise<T> {
    const seconds = Math.ceil(this.#services.timeoutMs / 1000) * 2;
    return this.#services.locker.withLock(
      await this.#key("token", owner, canonical(server)),
      work,
      { leaseSeconds: seconds, waitSeconds: seconds, ...options },
    );
  }

  /**
   * Changes the count of new logins, and nothing else of the stored token.
   */
  async #count(server: string, owner: string, stepUps: number | undefined): Promise<void> {
    await this.#locked(server, owner, {}, async () => {
      const current = await this.#grant(server, owner);
      if (current !== undefined) {
        await this.#put({ ...current, stepUps });
      }
    });
  }

  /**
   * One renewal at a time for each owner and server.
   */
  async #renew(
    server: ZitadelResourceUrl,
    owner: string,
    old: Stored,
    options: ZitadelCallOptions,
  ): Promise<Stored> {
    const renewed = await this.#locked(server, owner, options, async () => {
      const current = await this.#grant(server, owner);
      if (current === undefined || current.access !== old.access) {
        return current;
      }
      if (current.refresh === undefined) {
        return undefined;
      }
      try {
        const { clientId, tokens: client } = await this.#tokenClient(
          current.issuer,
          server,
          options,
        );
        // A refresh token goes only to the client that got it.
        if (clientId !== current.clientId) {
          return undefined;
        }
        const refresh = ZitadelRefreshToken.from(current.refresh);
        const next = await client.request(
          new ZitadelRefreshGrant(refresh, { resources: [server] }),
        );
        return await this.#save(current, next);
      } catch (error) {
        if (ZitadelAuthError.is(error, "server_refused") && error.serverError !== undefined) {
          return undefined;
        }
        throw error;
      }
    });
    return renewed ?? this.#login(server, owner, undefined, { scopes: old.scopes }, options);
  }

  async #key(...parts: readonly string[]): Promise<string> {
    const text = new TextEncoder().encode(parts.join("\0"));
    const digest = await crypto.subtle.digest("SHA-256", text);
    const hex = Array.from(new Uint8Array(digest), (byte) => byte.toString(16).padStart(2, "0"));
    return `zitadel:mcp:${hex.join("")}`;
  }

  #seal(value: Stored): Promise<string> {
    return this.#sealer.seal("mcp-client", JSON.stringify(value));
  }

  async #open(sealed: string | undefined): Promise<Stored | undefined> {
    const plain = sealed === undefined ? undefined : await this.#sealer.open("mcp-client", sealed);
    return plain === undefined ? undefined : (JSON.parse(plain) as Stored);
  }

  async #grant(server: string, owner: string): Promise<Stored | undefined> {
    const key = await this.#key("token", owner, canonical(server));
    const found = await this.#open(await this.#store.get(key));
    return found?.access === undefined ? undefined : found;
  }

  async #put(grant: Stored): Promise<void> {
    const key = await this.#key("token", grant.owner, canonical(grant.server));
    await this.#keep(grant.owner, key, grant, recordSeconds);
  }

  async #keep(owner: string, key: string, record: Stored, lifeSeconds: number): Promise<void> {
    const sealed = await this.#seal(record);
    if (this.#store instanceof ZitadelMemoryTokenStore) {
      putOwned(this.#store, owner, key, sealed, lifeSeconds);
      return;
    }
    await this.#store.put(key, sealed, lifeSeconds);
  }

  async #save(record: Stored, tokens: ZitadelTokenSet): Promise<Stored> {
    const now = this.#services.clock.now().getTime();
    const grant: Stored = {
      ...record,
      access: tokens.accessToken.reveal(),
      refresh: tokens.refreshToken?.reveal() ?? record.refresh,
      expires: Math.floor((tokens.expiresAt?.getTime() ?? now + 3_600_000) / 1000),
    };
    await this.#put(grant);
    return grant;
  }
}
