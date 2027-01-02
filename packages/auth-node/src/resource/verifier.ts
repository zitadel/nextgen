import { ZitadelAttributes } from "../telemetry/telemetry.ts";
import { observe, server } from "../telemetry/channel.ts";
import type { ZitadelAccessToken } from "../credential/credential.ts";
import {
  checkExpectation,
  ZitadelV5Dialect,
  type ZitadelDialect,
  type ZitadelExpectation,
  type ZitadelPrincipal,
  type ZitadelTokenVerifier,
} from "../dialect/dialect.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import { base64Url, fromBase64Url, type ZitadelAlgorithm, ZitadelJwt } from "../jose/jose.ts";
import type { ZitadelKeySet } from "../jose/keyset.ts";
import type { ZitadelTokenClient } from "../grant/grant.ts";
import type { ZitadelCallOptions, ZitadelServices } from "../port/port.ts";

function typeName(value: string): string {
  return value.toLowerCase().replace(/^application\//, "");
}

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
  if (header.typ !== undefined && typeof header.typ !== "string") {
    throw new ZitadelAuthError("token_invalid", {});
  }
  const type = typeName(header.typ ?? "");
  const idOnly = ["nonce", "at_hash", "sid", "azp", "events"];
  const access =
    want === undefined
      ? type === "at+jwt" ||
        ((type === "jwt" || type === "") &&
          !idOnly.some((one) => one in claims) &&
          typeof claims.jti === "string" &&
          claims.jti !== "")
      : type === typeName(want);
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
    client: ZitadelTokenClient,
    options: {
      readonly cacheForSeconds?: number | undefined;
      /**
       * Default: Nextgen, the next generation of Zitadel.
       */
      readonly dialect?: ZitadelDialect | undefined;
    } = {},
  ) {
    this.#client = client;
    this.#dialect = options.dialect ?? new ZitadelV5Dialect();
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
    // Some servers call a refresh token active. It is no access token.
    if (claims.active !== true || String(claims.token_type).toLowerCase() === "refresh_token") {
      throw new ZitadelAuthError("token_invalid", {});
    }
    // A resource that expects one type refuses an opaque token that does not name its type.
    const wantedType = want.tokenType;
    const heldType = claims.token_type;
    if (
      wantedType !== undefined &&
      (typeof heldType !== "string" || typeName(heldType) !== typeName(wantedType))
    ) {
      throw new ZitadelAuthError("token_invalid", {});
    }
    // Without an end, a token would stay good when the server forgets it.
    if (
      typeof claims.exp !== "number" ||
      (typeof claims.nbf === "number" && claims.nbf > now + 60)
    ) {
      throw new ZitadelAuthError("token_invalid", {});
    }
    if (claims.exp <= now) {
      throw new ZitadelAuthError("token_expired", {});
    }
    if (claims.iss !== want.issuer) {
      throw new ZitadelAuthError("token_invalid", {});
    }
    const audience = Array.isArray(claims.aud) ? claims.aud : [claims.aud];
    if (!want.audiences.some((one) => audience.includes(one))) {
      throw new ZitadelAuthError("token_invalid", {});
    }
    const life = Math.min(this.#cacheForSeconds, claims.exp - now);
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
