import { ZitadelAttributes } from "../telemetry/telemetry.ts";
import { observe, server } from "../telemetry/channel.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import type { ZitadelIssuer } from "../identifier/identifier.ts";
import type { ZitadelCallOptions, ZitadelServices } from "../port/port.ts";

// The size limit of an answer of a server.
const maxAnswer = 1024 * 1024;

/**
 * The text of an answer of a server, of 1 MiB at most.
 *
 * @internal
 */
export async function boundedText(response: Response): Promise<string> {
  const chunks: Uint8Array<ArrayBuffer>[] = [];
  let size = 0;
  for await (const chunk of response.body ?? []) {
    size += chunk.byteLength;
    if (size > maxAnswer) {
      throw new Error("the answer is too large");
    }
    chunks.push(chunk as Uint8Array<ArrayBuffer>);
  }
  return new Blob(chunks).text();
}

/**
 * Addresses and abilities of one login server, from discovery or passed by hand.
 */
export interface ZitadelServerMetadata {
  readonly issuer: string;
  readonly authorizationEndpoint?: string | undefined;
  readonly tokenEndpoint: string;
  readonly keysUrl?: string | undefined;
  readonly introspectionEndpoint?: string | undefined;
  readonly revocationEndpoint?: string | undefined;
  readonly endSessionEndpoint?: string | undefined;
  readonly userinfoEndpoint?: string | undefined;
  /**
   * RFC 9207: the server puts `iss` into each authorization answer.
   */
  readonly authorizationResponseIssParameterSupported?: boolean | undefined;
  readonly clientIdMetadataDocumentSupported?: boolean | undefined;
  /**
   * RFC 9449: the algorithms of DPoP proofs that the server accepts.
   */
  readonly dpopSigningAlgValuesSupported?: readonly string[] | undefined;
}

const fields = {
  authorizationEndpoint: "authorization_endpoint",
  tokenEndpoint: "token_endpoint",
  keysUrl: "jwks_uri",
  introspectionEndpoint: "introspection_endpoint",
  revocationEndpoint: "revocation_endpoint",
  endSessionEndpoint: "end_session_endpoint",
  userinfoEndpoint: "userinfo_endpoint",
} as const;

/**
 * True for `https`, and for `http` on a loopback host.
 *
 * @example
 * ```ts
 * isSecureUrl("https://id.example.com"); // true
 * ```
 */
export function isSecureUrl(value: string): boolean {
  if (!URL.canParse(value)) {
    return false;
  }
  const url = new URL(value);
  return (
    url.protocol === "https:" ||
    (url.protocol === "http:" && ["localhost", "127.0.0.1", "[::1]"].includes(url.hostname))
  );
}

/**
 * Turns a discovery document into {@link ZitadelServerMetadata}.
 *
 * @throws ZitadelAuthError `issuer_mismatch` if the document names another
 * issuer, and `server_refused` if it has no usable token address.
 *
 * @example
 * ```ts
 * const metadata = parseServerMetadata(document, issuer);
 * ```
 */
export function parseServerMetadata(document: unknown, issuer: string): ZitadelServerMetadata {
  const source = (typeof document === "object" && document !== null ? document : {}) as Record<
    string,
    unknown
  >;
  if (typeof document !== "object" || document === null || Array.isArray(document)) {
    throw new ZitadelAuthError("server_refused", {});
  }
  if (source.issuer !== issuer) {
    throw new ZitadelAuthError("issuer_mismatch", {});
  }
  const found: Record<string, unknown> = { issuer };
  for (const [name, wire] of Object.entries(fields)) {
    const value = source[wire];
    if (typeof value === "string" && isSecureUrl(value)) {
      found[name] = value;
    }
  }
  if (found.tokenEndpoint === undefined) {
    throw new ZitadelAuthError("server_refused", {});
  }
  found.authorizationResponseIssParameterSupported =
    source.authorization_response_iss_parameter_supported === true;
  found.clientIdMetadataDocumentSupported = source.client_id_metadata_document_supported === true;
  const algorithms = source.dpop_signing_alg_values_supported;
  if (Array.isArray(algorithms)) {
    found.dpopSigningAlgValuesSupported = algorithms.filter((one) => typeof one === "string");
  }
  return Object.freeze(found) as unknown as ZitadelServerMetadata;
}

/**
 * Reads OpenID Connect Discovery and RFC 8414 metadata, and caches it for an
 * hour. Building it makes no call.
 *
 * @example
 * ```ts
 * const metadata = await auth.metadata();
 * ```
 */
export class ZitadelDiscovery {
  readonly #services: ZitadelServices;

  constructor(services: ZitadelServices) {
    this.#services = services;
  }

  async discover(
    issuer: ZitadelIssuer | string,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelServerMetadata> {
    const key = `zitadel:metadata:${issuer}`;
    const cached = await this.#services.cache.get(key, options);
    if (cached !== undefined) {
      return parseServerMetadata(JSON.parse(cached), issuer);
    }
    return observe(ZitadelAttributes.spanMetadataFetch, server(issuer), (attributes) =>
      this.#fetch(issuer, key, attributes, options),
    );
  }

  async #fetch(
    issuer: ZitadelIssuer | string,
    key: string,
    attributes: Record<string, unknown>,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelServerMetadata> {
    const url = new URL(issuer);
    const path = url.pathname.replace(/\/$/, "");
    const addresses = [
      `${issuer.replace(/\/$/, "")}/.well-known/openid-configuration`,
      `${url.origin}/.well-known/oauth-authorization-server${path}`,
    ];
    // An outage at one address is no refusal because the other one is unknown.
    let down = false;
    for (const address of addresses) {
      let response: Response;
      let document: unknown;
      try {
        const signal = AbortSignal.timeout(this.#services.timeoutMs);
        response = await this.#services.fetch(address, {
          headers: { accept: "application/json" },
          redirect: "error",
          signal: options?.signal ? AbortSignal.any([options.signal, signal]) : signal,
        });
        attributes[ZitadelAttributes.statusCode] = response.status;
        document = response.ok ? JSON.parse(await boundedText(response)) : undefined;
      } catch (cause) {
        options?.signal?.throwIfAborted();
        throw new ZitadelAuthError("server_unavailable", {}, { cause });
      }
      if (document !== undefined) {
        const metadata = parseServerMetadata(document, issuer);
        await this.#services.cache.put(key, JSON.stringify(document), 3600, options);
        return metadata;
      }
      down ||= response.status >= 500;
    }
    throw new ZitadelAuthError(down ? "server_unavailable" : "server_refused", {});
  }
}
