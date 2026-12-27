import { ZitadelAuthError } from "../failure/failure.ts";
import type { ZitadelClientId } from "../identifier/identifier.ts";
import { ZitadelJwt, type ZitadelSigner } from "../jose/jose.ts";
import { type ZitadelCallOptions, type ZitadelClock, systemClock } from "../port/port.ts";
import type { ZitadelSecret } from "./token.ts";
export { ZitadelSecret, ZitadelAccessToken, ZitadelRefreshToken, ZitadelIdToken } from "./token.ts";
export { ZitadelSealer } from "./sealer.ts";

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
