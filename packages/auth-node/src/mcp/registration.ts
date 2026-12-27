import {
  type ZitadelCredential,
  ZitadelPublicCredential,
  ZitadelSignedCredential,
} from "../credential/credential.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import type { ZitadelClientId, ZitadelIssuer } from "../identifier/identifier.ts";
import type { ZitadelSigner } from "../jose/jose.ts";
import type { ZitadelServerMetadata } from "../metadata/metadata.ts";
import type { ZitadelCallOptions } from "../port/port.ts";

/**
 * The client ID and credential that a registration returns.
 */
export interface ZitadelRegisteredClient {
  readonly clientId: ZitadelClientId;
  readonly credential: ZitadelCredential;
}

/**
 * Makes the application known to a login server.
 */
export interface ZitadelRegistration {
  /**
   * `undefined` if this way does not apply to the server.
   */
  client(
    server: ZitadelServerMetadata,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelRegisteredClient | undefined>;
}

/**
 * A client ID that an administrator created for one login server.
 *
 * @example
 * ```ts
 * const registration = new ZitadelFixedRegistration({ issuer, clientId });
 * ```
 */
export class ZitadelFixedRegistration implements ZitadelRegistration {
  readonly #issuer: ZitadelIssuer;
  readonly #client: ZitadelRegisteredClient;

  constructor(options: {
    readonly issuer: ZitadelIssuer;
    readonly clientId: ZitadelClientId;
    /**
     * Default: a public client.
     */
    readonly credential?: ZitadelCredential | undefined;
  }) {
    this.#issuer = options.issuer;
    this.#client = {
      clientId: options.clientId,
      credential: options.credential ?? new ZitadelPublicCredential(options.clientId),
    };
  }

  async client(server: ZitadelServerMetadata): Promise<ZitadelRegisteredClient | undefined> {
    return server.issuer === this.#issuer ? this.#client : undefined;
  }
}

/**
 * What a platform says about itself to a login server.
 */
export interface ZitadelClientInfo {
  readonly name: string;
  readonly redirectUrls: readonly URL[];
  /**
   * Default: `native` if every redirect address is local, else `web`.
   */
  readonly applicationType?: "native" | "web" | undefined;
  readonly clientUrl?: URL | undefined;
  readonly logoUrl?: URL | undefined;
  /**
   * Default: `authorization_code` and `refresh_token`.
   */
  readonly grantTypes?: readonly string[] | undefined;
  /**
   * Default: `code`.
   */
  readonly responseTypes?: readonly string[] | undefined;
}

function local(url: URL): boolean {
  return (
    !["http:", "https:"].includes(url.protocol) ||
    ["localhost", "127.0.0.1", "[::1]"].includes(url.hostname)
  );
}

/**
 * A Client ID Metadata Document: the client ID is the address of this document,
 * which the application serves with {@link ZitadelClientDocument.handler}.
 *
 * @example
 * ```ts
 * const document = new ZitadelClientDocument({
 *   url: new URL("https://agent.example.com/client.json"),
 *   info: { name: "Agent", redirectUrls: [new URL("https://agent.example.com/callback")] },
 * });
 * app.get("/client.json", (c) => document.handler()(c.req.raw));
 * ```
 */
export class ZitadelClientDocument implements ZitadelRegistration {
  readonly #url: URL;
  readonly #fields: Readonly<Record<string, unknown>>;
  readonly #signer: ZitadelSigner | undefined;
  readonly #cacheForSeconds: number;

  /**
   * @throws ZitadelAuthError `config_invalid`
   */
  constructor(options: {
    /**
     * An https address with a path.
     */
    readonly url: URL;
    readonly info: ZitadelClientInfo;
    /**
     * With it the platform proves itself with `private_key_jwt`.
     */
    readonly signer?: ZitadelSigner | undefined;
    /**
     * Default one hour.
     */
    readonly cacheForSeconds?: number | undefined;
  }) {
    const { url, info, signer } = options;
    const cacheForSeconds = options.cacheForSeconds ?? 3600;
    if (
      url.protocol !== "https:" ||
      url.pathname === "/" ||
      url.hash !== "" ||
      url.username !== "" ||
      url.password !== "" ||
      !info.name ||
      info.redirectUrls.length === 0 ||
      !(Number.isInteger(cacheForSeconds) && cacheForSeconds >= 0)
    ) {
      throw new ZitadelAuthError("config_invalid", { field: "clientDocument" });
    }
    this.#url = url;
    this.#signer = signer;
    this.#cacheForSeconds = cacheForSeconds;
    const key = signer?.publicKey();
    this.#fields = Object.freeze({
      client_id: url.href,
      client_name: info.name,
      redirect_uris: info.redirectUrls.map((one) => one.href),
      application_type: info.applicationType ?? (info.redirectUrls.every(local) ? "native" : "web"),
      ...(info.clientUrl && { client_uri: info.clientUrl.href }),
      ...(info.logoUrl && { logo_uri: info.logoUrl.href }),
      grant_types: info.grantTypes ?? ["authorization_code", "refresh_token"],
      response_types: info.responseTypes ?? ["code"],
      token_endpoint_auth_method: key ? "private_key_jwt" : "none",
      ...(key && {
        jwks: {
          keys: [
            { ...key.jwk, alg: key.algorithm, use: "sig", ...(key.keyId && { kid: key.keyId }) },
          ],
        },
      }),
    });
  }

  toJSON(): Readonly<Record<string, unknown>> {
    return this.#fields;
  }

  /**
   * Answers `GET` and `HEAD` at the path of the document.
   */
  handler(): (request: Request) => Promise<Response> {
    const body = JSON.stringify(this.#fields);
    return async (request) => {
      if (new URL(request.url).pathname !== this.#url.pathname) {
        return new Response(null, { status: 404 });
      }
      if (request.method !== "GET" && request.method !== "HEAD") {
        return new Response(null, { status: 405, headers: { allow: "GET, HEAD" } });
      }
      return new Response(request.method === "HEAD" ? null : body, {
        headers: {
          "content-type": "application/json",
          "cache-control": `public, max-age=${this.#cacheForSeconds}`,
        },
      });
    };
  }

  async client(server: {
    readonly clientIdMetadataDocumentSupported?: boolean | undefined;
  }): Promise<ZitadelRegisteredClient | undefined> {
    if (!server.clientIdMetadataDocumentSupported) {
      return undefined;
    }
    const clientId = this.#url.href as ZitadelClientId;
    const credential = this.#signer
      ? new ZitadelSignedCredential(this.#signer, { clientId })
      : new ZitadelPublicCredential(clientId);
    return { clientId, credential };
  }
}
