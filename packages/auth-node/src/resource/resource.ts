import { ZitadelAttributes } from "../telemetry/attributes.ts";
import { observe, server } from "../telemetry/channel.ts";
import type { ZitadelProofChecker } from "../proof/signature.ts";
import { ZitadelAccessToken } from "../credential/credential.ts";
import {
  checkExpectation,
  ZitadelV4Dialect,
  type ZitadelDialect,
  type ZitadelExpectation,
  type ZitadelPrincipal,
  type ZitadelPrincipalKind,
  type ZitadelTokenVerifier,
} from "../dialect/dialect.ts";
import {
  ZitadelAuthError,
  ZitadelChallenge,
  type ZitadelChallengeFields,
} from "../failure/failure.ts";
import {
  ZitadelAudience,
  type ZitadelIssuer,
  type ZitadelResourceUrl,
  type ZitadelRole,
  type ZitadelScope,
} from "../identifier/identifiers.ts";
import {
  base64Url,
  fromBase64Url,
  type ZitadelAlgorithm,
  ZitadelJwt,
  type ZitadelKeySet,
} from "../jose/jose.ts";
import type { ZitadelTokenClient } from "../grant/grant.ts";
import { refusal, refuse, type ZitadelGuard, type ZitadelGuardResult } from "../guard/guard.ts";
import type { ZitadelCallOptions, ZitadelServices } from "../port/port.ts";

/**
 * ZITADEL v4 writes the type `JWT`, so an ID token and a logout token are told
 * apart by their claims.
 */
function requireAccessToken(token: string, want: string | undefined): void {
  const claims = ZitadelJwt.peek(token);
  let header: Readonly<Record<string, unknown>>;
  try {
    header = JSON.parse(
      new TextDecoder().decode(fromBase64Url(token.split(".")[0] ?? "")),
    ) as Record<string, unknown>;
  } catch {
    throw new ZitadelAuthError("token_invalid", {});
  }
  const name = (value: unknown): string =>
    String(value ?? "")
      .toLowerCase()
      .replace(/^application\//, "");
  const type = name(header.typ);
  const idOnly = ["nonce", "at_hash", "sid", "azp", "events"];
  const access =
    want === undefined
      ? type === "at+jwt" ||
        ((type === "jwt" || type === "") &&
          !idOnly.some((one) => one in claims) &&
          typeof claims.jti === "string")
      : type === name(want);
  if (!access) {
    throw new ZitadelAuthError("token_invalid", {});
  }
}

/**
 * Checks a signed access token without a call to the server, RFC 9068.
 *
 * @example
 * ```ts
 * const verifier = new ZitadelLocalVerifier({ keys, dialect });
 * ```
 */
export class ZitadelLocalVerifier implements ZitadelTokenVerifier {
  readonly #jwt: ZitadelJwt;
  readonly #keys: (options?: ZitadelCallOptions) => Promise<Pick<ZitadelKeySet, "keys">>;
  readonly #dialect: ZitadelDialect;

  constructor(options: {
    readonly keys: (options?: ZitadelCallOptions) => Promise<Pick<ZitadelKeySet, "keys">>;
    readonly dialect: ZitadelDialect;
    readonly clock?: ZitadelServices["clock"] | undefined;
    readonly leewaySeconds?: number | undefined;
    readonly algorithms?: readonly ZitadelAlgorithm[] | undefined;
  }) {
    this.#jwt = new ZitadelJwt(options);
    this.#keys = options.keys;
    this.#dialect = options.dialect;
  }

  async verify(
    token: ZitadelAccessToken,
    want: ZitadelExpectation,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelPrincipal> {
    checkExpectation(want);
    const keys = await this.#keys(options);
    requireAccessToken(token.reveal(), want.tokenType);
    return observe(ZitadelAttributes.spanTokenVerify, server(want.issuer), async (attributes) => {
      const claims = await this.#jwt.verify(token.reveal(), (kid) => keys.keys(kid), {
        issuer: want.issuer,
        audiences: want.audiences,
      });
      const principal = this.#dialect.principal(claims, token);
      attributes[ZitadelAttributes.tokenKind] = principal.kind;
      return principal;
    });
  }
}

/**
 * Asks the server whether a token is valid, RFC 7662. A positive answer is kept
 * for `cacheForSeconds`, never past the expiry of the token.
 *
 * @example
 * ```ts
 * const verifier = new ZitadelRemoteVerifier(auth.tokenClient);
 * ```
 */
export class ZitadelRemoteVerifier implements ZitadelTokenVerifier {
  readonly #client: Pick<ZitadelTokenClient, "introspect">;
  readonly #dialect: ZitadelDialect;
  readonly #services: Pick<ZitadelServices, "cache" | "clock">;
  readonly #cacheForSeconds: number;

  constructor(
    client: Pick<ZitadelTokenClient, "introspect" | "services">,
    options: {
      readonly cacheForSeconds?: number | undefined;
      /**
       * Default: ZITADEL v4.
       */
      readonly dialect?: ZitadelDialect | undefined;
    } = {},
  ) {
    this.#client = client;
    this.#dialect = options.dialect ?? new ZitadelV4Dialect();
    this.#services = client.services;
    this.#cacheForSeconds = options.cacheForSeconds ?? 0;
  }

  async verify(
    token: ZitadelAccessToken,
    want: ZitadelExpectation,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelPrincipal> {
    checkExpectation(want);
    const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(token.reveal()));
    const key = `zitadel:introspection:${base64Url(new Uint8Array(digest))}`;
    let claims = await this.#cached(key);
    const fresh = claims === undefined;
    claims ??= await observe(ZitadelAttributes.spanTokenIntrospect, server(want.issuer), () =>
      this.#client.introspect(token, options),
    );
    const now = this.#services.clock.now().getTime() / 1000;
    if (claims.active !== true) {
      throw new ZitadelAuthError("token_invalid", {});
    }
    if (typeof claims.exp === "number" && claims.exp <= now) {
      throw new ZitadelAuthError("token_expired", {});
    }
    if (claims.iss !== want.issuer) {
      throw new ZitadelAuthError("token_invalid", {});
    }
    const audience = Array.isArray(claims.aud) ? claims.aud : [claims.aud];
    if (!want.audiences.some((one) => audience.includes(one))) {
      throw new ZitadelAuthError("token_invalid", {});
    }
    const life = Math.min(
      this.#cacheForSeconds,
      typeof claims.exp === "number" ? claims.exp - now : this.#cacheForSeconds,
    );
    if (fresh && life >= 1) {
      // A cache failure is not an answer.
      await this.#services.cache
        .put(key, JSON.stringify(claims), Math.floor(life))
        .catch(() => undefined);
    }
    return this.#dialect.principal(claims, token);
  }

  async #cached(key: string): Promise<Readonly<Record<string, unknown>> | undefined> {
    if (this.#cacheForSeconds <= 0) {
      return undefined;
    }
    const value = await this.#services.cache.get(key).catch(() => undefined);
    return value === undefined ? undefined : (JSON.parse(value) as Record<string, unknown>);
  }
}

/**
 * Checks a signed token locally, and asks the server about an opaque one.
 *
 * @example
 * ```ts
 * const verifier = new ZitadelTokenFormVerifier(local, remote);
 * ```
 */
export class ZitadelTokenFormVerifier implements ZitadelTokenVerifier {
  readonly #local: ZitadelTokenVerifier;
  readonly #remote: ZitadelTokenVerifier;

  constructor(local: ZitadelTokenVerifier, remote: ZitadelTokenVerifier) {
    this.#local = local;
    this.#remote = remote;
  }

  verify(
    token: ZitadelAccessToken,
    want: ZitadelExpectation,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelPrincipal> {
    const verifier = ZitadelJwt.looksLike(token.reveal()) ? this.#local : this.#remote;
    return verifier.verify(token, want, options);
  }
}

/**
 * The metadata file of a protected resource, RFC 9728.
 *
 * @example
 * ```ts
 * return api.document().toResponse();
 * ```
 */
export class ZitadelResourceDocument {
  readonly #fields: Readonly<Record<string, unknown>>;
  /**
   * The address of the document.
   */
  readonly url: string;

  constructor(options: {
    readonly resource: ZitadelResourceUrl;
    readonly issuers: readonly string[];
    readonly scopes?: readonly ZitadelScope[] | undefined;
  }) {
    const resource = new URL(options.resource);
    const path = resource.pathname === "/" ? "" : resource.pathname;
    this.url = `${resource.origin}/.well-known/oauth-protected-resource${path}`;
    this.#fields = Object.freeze({
      resource: options.resource,
      authorization_servers: options.issuers,
      ...(options.scopes?.length && { scopes_supported: options.scopes.map(String) }),
      bearer_methods_supported: ["header"],
    });
  }

  toJSON(): Readonly<Record<string, unknown>> {
    return this.#fields;
  }

  toResponse(): Response {
    return Response.json(this.#fields, { headers: { "access-control-allow-origin": "*" } });
  }
}

export interface ZitadelProtectedResourceOptions {
  /**
   * Default: the address of the resource. On Zitadel v4 set it to the project ID.
   */
  readonly audiences?: readonly ZitadelAudience[] | undefined;
  readonly issuer?: ZitadelIssuer | undefined;
  readonly tokenType?: string | undefined;
  /**
   * The token must have all of them.
   */
  readonly scopes?: readonly ZitadelScope[] | undefined;
  /**
   * The caller must have one of them.
   */
  readonly roles?: readonly ZitadelRole[] | undefined;
  /**
   * Default: users only.
   */
  readonly callers?: readonly ZitadelPrincipalKind[] | undefined;
  readonly verifier?: ZitadelTokenVerifier | undefined;
  /**
   * Every checker must pass.
   */
  readonly proofs?: readonly ZitadelProofChecker[] | undefined;
  readonly problemDetails?: boolean | undefined;
}

/**
 * One API with its address, audiences, permissions and callers.
 *
 * @example
 * ```ts
 * const orders = auth.resource(ZitadelResourceUrl.from("https://orders.example.com"));
 * const handler = wrap(orders.guard(), async (_request, { principal }) => new Response(principal?.id));
 * ```
 */
export class ZitadelProtectedResource {
  readonly expectation: ZitadelExpectation;
  readonly document: ZitadelResourceDocument;
  readonly #options: ZitadelProtectedResourceOptions;
  readonly #verifier: ZitadelTokenVerifier;

  constructor(
    address: ZitadelResourceUrl,
    options: ZitadelProtectedResourceOptions & {
      readonly issuer: ZitadelIssuer;
      readonly verifier: ZitadelTokenVerifier;
    },
  ) {
    const audiences = options.audiences ?? [ZitadelAudience.from(address)];
    this.expectation = Object.freeze({
      issuer: options.issuer,
      audiences: audiences as ZitadelExpectation["audiences"],
      tokenType: options.tokenType,
    });
    checkExpectation(this.expectation);
    if (options.callers?.length === 0) {
      throw new ZitadelAuthError("config_invalid", { field: "callers" });
    }
    this.document = new ZitadelResourceDocument({
      resource: address,
      issuers: [options.issuer],
      scopes: options.scopes,
    });
    this.#options = options;
    this.#verifier = options.verifier;
  }

  guard(): ZitadelGuard {
    const name = "resource";
    return { name, decide: (request: Request) => this.#decide(request) } as ZitadelGuard;
  }

  async #decide(request: Request): Promise<ZitadelGuardResult> {
    const {
      scopes = [],
      roles = [],
      callers = ["user"],
      proofs = [],
      problemDetails = false,
    } = this.#options;
    const challenge = (values: ZitadelChallengeFields = {}): ZitadelChallenge =>
      new ZitadelChallenge({ ...values, resourceMetadata: this.document.url });
    const header = request.headers.get("authorization");
    const found = header === null ? null : /^Bearer +([A-Za-z0-9._~+/=-]+)$/i.exec(header);
    if (
      new URL(request.url).searchParams.has("access_token") ||
      (header !== null && found === null)
    ) {
      return refuse(400, "token_invalid", {
        challenge: challenge({ error: "invalid_request" }),
        problemDetails,
      });
    }
    if (found?.[1] === undefined) {
      return refuse(401, "login_required", { challenge: challenge(), problemDetails });
    }
    let principal: ZitadelPrincipal;
    try {
      const call = { signal: request.signal };
      principal = await this.#verifier.verify(
        ZitadelAccessToken.from(found[1]),
        this.expectation,
        call,
      );
      // A token that is bound to a key is never accepted as a bearer token without its checker.
      if (principal.claims.cnf !== undefined && proofs.length === 0) {
        throw new ZitadelAuthError("proof_invalid", {});
      }
      for (const checker of proofs) {
        await checker.check(request, principal.claims, call);
      }
    } catch (error) {
      const result = refusal(error, problemDetails);
      if (result.status === 401) {
        result.headers.set("www-authenticate", challenge({ error: "invalid_token" }).toString());
      }
      return result;
    }
    if (!callers.includes(principal.kind)) {
      return refuse(403, "permission_missing", { problemDetails });
    }
    if (!scopes.every((scope) => principal.hasScope(scope))) {
      return refuse(403, "permission_missing", {
        challenge: challenge({ error: "insufficient_scope", scope: scopes.map(String) }),
        problemDetails,
      });
    }
    if (roles.length > 0 && !roles.some((role) => principal.holds(role))) {
      return refuse(403, "permission_missing", { problemDetails });
    }
    return { kind: "proceed", principal };
  }
}
