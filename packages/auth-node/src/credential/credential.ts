import { ZitadelAuthError } from "../failure/failure.ts";
import type { ZitadelClientId } from "../identifier/identifiers.ts";
import { base64Url, fromBase64Url, ZitadelJwt, type ZitadelSigner } from "../jose/jose.ts";
import { type ZitadelCallOptions, type ZitadelClock, systemClock } from "../port/port.ts";

const redacted = "[redacted]";
const inspect = Symbol.for("nodejs.util.inspect.custom");

/**
 * A secret text. Every printing, logging and serialization path shows
 * `[redacted]`. Only {@link ZitadelSecret.reveal} gives the value.
 *
 * @example
 * ```ts
 * const secret = ZitadelSecret.from(process.env.ZITADEL_CLIENT_SECRET ?? "");
 * ```
 */
export class ZitadelSecret {
  readonly #value: string;

  protected constructor(value: string) {
    if (value === "") {
      throw new ZitadelAuthError("config_invalid", { field: "secret" });
    }
    this.#value = value;
    Object.defineProperty(this, inspect, { value: () => redacted });
    Object.freeze(this);
  }

  static from(value: string): ZitadelSecret {
    return new ZitadelSecret(value);
  }

  reveal(): string {
    return this.#value;
  }

  toString(): string {
    return redacted;
  }

  toJSON(): string {
    return redacted;
  }
}

/**
 * An access token, hidden like a {@link ZitadelSecret}.
 *
 * @example
 * ```ts
 * const token = ZitadelAccessToken.from(value);
 * ```
 */
export class ZitadelAccessToken extends ZitadelSecret {
  declare readonly kind: "access_token";

  static override from(value: string): ZitadelAccessToken {
    return new ZitadelAccessToken(value);
  }
}

/**
 * A refresh token, hidden like a {@link ZitadelSecret}.
 *
 * @example
 * ```ts
 * const token = ZitadelRefreshToken.from(value);
 * ```
 */
export class ZitadelRefreshToken extends ZitadelSecret {
  declare readonly use: "refresh_token";

  static override from(value: string): ZitadelRefreshToken {
    return new ZitadelRefreshToken(value);
  }
}

/**
 * An ID token, hidden like a {@link ZitadelSecret}.
 *
 * @example
 * ```ts
 * const token = ZitadelIdToken.from(value);
 * ```
 */
export class ZitadelIdToken extends ZitadelSecret {
  declare readonly purpose: "id_token";

  static override from(value: string): ZitadelIdToken {
    return new ZitadelIdToken(value);
  }
}

/**
 * One request to a token, revocation or introspection address.
 */
export interface ZitadelTokenRequest {
  readonly url: string;
  readonly headers: Readonly<Record<string, string>>;
  readonly body: URLSearchParams;
  /**
   * The issuer of the login server, and the client ID of the application.
   */
  readonly issuer?: string | undefined;
  readonly clientId?: ZitadelClientId | undefined;
}

/**
 * Proves the identity of the application on a {@link ZitadelTokenRequest}.
 */
export interface ZitadelCredential {
  authenticate(
    request: ZitadelTokenRequest,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelTokenRequest>;
}

function withBody(
  request: ZitadelTokenRequest,
  values: Readonly<Record<string, string>>,
): ZitadelTokenRequest {
  const body = new URLSearchParams(request.body);
  for (const [name, value] of Object.entries(values)) {
    body.set(name, value);
  }
  return { ...request, body };
}

/**
 * An application without a secret. PKCE protects the login.
 *
 * @example
 * ```ts
 * const credential = new ZitadelPublicCredential(clientId);
 * ```
 */
export class ZitadelPublicCredential implements ZitadelCredential {
  readonly #clientId: ZitadelClientId;

  constructor(clientId: ZitadelClientId) {
    this.#clientId = clientId;
  }

  async authenticate(request: ZitadelTokenRequest): Promise<ZitadelTokenRequest> {
    return withBody(request, { client_id: this.#clientId });
  }
}

/**
 * A client secret, sent in the Basic header by default, or in the body.
 *
 * @example
 * ```ts
 * const credential = new ZitadelSecretCredential(clientId, secret);
 * ```
 */
export class ZitadelSecretCredential implements ZitadelCredential {
  readonly #clientId: ZitadelClientId;
  readonly #secret: ZitadelSecret;
  readonly #placement: "header" | "body";

  constructor(
    clientId: ZitadelClientId,
    secret: ZitadelSecret,
    placement: "header" | "body" = "header",
  ) {
    this.#clientId = clientId;
    this.#secret = secret;
    this.#placement = placement;
  }

  async authenticate(request: ZitadelTokenRequest): Promise<ZitadelTokenRequest> {
    if (this.#placement === "body") {
      return withBody(request, { client_id: this.#clientId, client_secret: this.#secret.reveal() });
    }
    // RFC 6749 section 2.3.1: both parts are form encoded before the Basic encoding.
    const form = (text: string): string => new URLSearchParams({ v: text }).toString().slice(2);
    const basic = btoa(`${form(this.#clientId)}:${form(this.#secret.reveal())}`);
    return { ...request, headers: { ...request.headers, authorization: `Basic ${basic}` } };
  }
}

/**
 * A JWT that the application signs with its own key, RFC 7523.
 *
 * @example
 * ```ts
 * const credential = new ZitadelSignedCredential(signer);
 * ```
 */
export class ZitadelSignedCredential implements ZitadelCredential {
  readonly #clientId: ZitadelClientId | undefined;
  readonly #signer: ZitadelSigner;
  readonly #clock: ZitadelClock;
  readonly #audience: string | undefined;

  constructor(
    signer: ZitadelSigner,
    options: {
      /**
       * Default: the client ID of the request.
       */
      readonly clientId?: ZitadelClientId | undefined;
      readonly clock?: ZitadelClock | undefined;
      /**
       * Default: the issuer of the request, as ZITADEL expects.
       */
      readonly audience?: string | undefined;
    } = {},
  ) {
    this.#clientId = options.clientId;
    this.#signer = signer;
    this.#clock = options.clock ?? systemClock;
    this.#audience = options.audience;
  }

  async authenticate(
    request: ZitadelTokenRequest,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelTokenRequest> {
    const now = Math.floor(this.#clock.now().getTime() / 1000);
    const clientId = this.#clientId ?? request.clientId;
    if (!clientId) {
      throw new ZitadelAuthError("config_invalid", { field: "clientId" });
    }
    const claims = {
      iss: clientId,
      sub: clientId,
      aud: this.#audience ?? request.issuer ?? new URL(request.url).origin,
      iat: now,
      exp: now + 60,
      jti: crypto.randomUUID(),
    };
    return withBody(request, {
      client_id: clientId,
      client_assertion_type: "urn:ietf:params:oauth:client-assertion-type:jwt-bearer",
      client_assertion: await new ZitadelJwt().sign(
        claims,
        this.#signer,
        { typ: "client-authentication+jwt" },
        options,
      ),
    });
  }
}

const encoder = new TextEncoder();

/**
 * Encryption with the configured secrets. The first secret encrypts and all of
 * them decrypt. The format is equal in all Zitadel auth libraries:
 *
 * `base64url(0x01 || nonce[12] || AES-256-GCM(plain, aad = purpose))` with
 * `key = HKDF-SHA256(secret, no salt, info = "zitadel/v1/" + purpose, 32 bytes)`.
 *
 * @example
 * ```ts
 * const sealer = new ZitadelSealer([ZitadelSecret.from("a secret of at least 32 bytes ...")]);
 * const sealed = await sealer.seal("session", "text");
 * ```
 */
export class ZitadelSealer {
  readonly #secrets: readonly ZitadelSecret[];

  constructor(secrets: readonly ZitadelSecret[]) {
    if (secrets.length === 0 || secrets.some((one) => encoder.encode(one.reveal()).length < 32)) {
      throw new ZitadelAuthError("config_invalid", { field: "secrets" });
    }
    this.#secrets = Object.freeze([...secrets]);
    Object.freeze(this);
  }

  async seal(purpose: string, plain: string): Promise<string> {
    const nonce = crypto.getRandomValues(new Uint8Array(12));
    const key = await derive(this.#secrets[0] as ZitadelSecret, purpose);
    const sealed = new Uint8Array(
      await crypto.subtle.encrypt(
        { name: "AES-GCM", iv: nonce, additionalData: encoder.encode(purpose) },
        key,
        encoder.encode(plain),
      ),
    );
    const out = new Uint8Array(13 + sealed.length);
    out[0] = 1;
    out.set(nonce, 1);
    out.set(sealed, 13);
    return base64Url(out);
  }

  /**
   * The text, or `undefined` if it was changed, is foreign, or has another purpose.
   */
  async open(purpose: string, value: string): Promise<string | undefined> {
    let raw: Uint8Array<ArrayBuffer>;
    try {
      raw = fromBase64Url(value);
    } catch {
      return undefined;
    }
    if (raw.length < 29 || raw[0] !== 1) {
      return undefined;
    }
    for (const secret of this.#secrets) {
      try {
        const plain = await crypto.subtle.decrypt(
          { name: "AES-GCM", iv: raw.slice(1, 13), additionalData: encoder.encode(purpose) },
          await derive(secret, purpose),
          raw.slice(13),
        );
        return new TextDecoder().decode(plain);
      } catch {
        // Another secret may open it.
      }
    }
    return undefined;
  }
}

async function derive(secret: ZitadelSecret, purpose: string): Promise<CryptoKey> {
  const material = await crypto.subtle.importKey(
    "raw",
    encoder.encode(secret.reveal()),
    "HKDF",
    false,
    ["deriveKey"],
  );
  return crypto.subtle.deriveKey(
    {
      name: "HKDF",
      hash: "SHA-256",
      salt: new Uint8Array(),
      info: encoder.encode(`zitadel/v1/${purpose}`),
    },
    material,
    { name: "AES-GCM", length: 256 },
    false,
    ["encrypt", "decrypt"],
  );
}
