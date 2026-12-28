import { ZitadelAttributes } from "../telemetry/telemetry.ts";
import { observe, server } from "../telemetry/channel.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import { type ZitadelIssuer, isLoopback } from "../identifier/identifier.ts";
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
  return url.protocol === "https:" || (url.protocol === "http:" && isLoopback(url.hostname));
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
    // A trailing slash in the configured issuer is a setting to fix, not a bad answer.
    if (issuer.endsWith("/") && source.issuer === issuer.slice(0, -1)) {
      throw new ZitadelAuthError("config_invalid", { field: "issuer" });
    }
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

const freshSeconds = 3600;
const retrySeconds = 30;
const keptSeconds = 86_400;

interface Kept {
  readonly until: number;
  readonly document: unknown;
}

/** The cached copy, none for an entry that is missing, unreadable or invalid. */
function kept(
  text: string | undefined,
  issuer: string,
): { until: number; metadata: ZitadelServerMetadata } | undefined {
  if (text === undefined) {
    return undefined;
  }
  try {
    const entry = JSON.parse(text) as Partial<Kept> | null;
    return typeof entry?.until === "number"
      ? { until: entry.until, metadata: parseServerMetadata(entry.document, issuer) }
      : undefined;
  } catch {
    return undefined;
  }
}

/**
 * Reads OpenID Connect Discovery and RFC 8414 metadata, and caches it for an
 * hour. While the server fails for a short time, the old copy is used for 24
 * hours at most, and the server is asked again after 30 seconds. An invalid answer
 * is an error. Building it makes no call.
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
    const entry = kept(
      await this.#tolerate(this.#services.cache.get(key, options), undefined, options),
      issuer,
    );
    const old = entry?.metadata;
    if (entry !== undefined && entry.until > this.#now()) {
      return entry.metadata;
    }
    const gate = `zitadel:metadata-retry:${issuer}`;
    if (
      old !== undefined &&
      !(await this.#tolerate(
        this.#services.cache.addIfAbsent(gate, retrySeconds, options),
        true,
        options,
      ))
    ) {
      return old;
    }
    const outcome = { temporary: false, invalid: false };
    try {
      return await observe(ZitadelAttributes.spanMetadataFetch, server(issuer), (attributes) =>
        this.#fetch(issuer, key, attributes, outcome, options),
      );
    } catch (error) {
      if (old !== undefined && outcome.temporary) {
        return old;
      }
      if (old !== undefined && outcome.invalid) {
        await this.#tolerate(this.#services.cache.put(key, "{}", 1, options), undefined, options);
      }
      throw error;
    }
  }

  /** A cache that fails holds nothing and takes nothing. */
  async #tolerate<T>(work: Promise<T>, otherwise: T, options?: ZitadelCallOptions): Promise<T> {
    try {
      return await work;
    } catch {
      options?.signal?.throwIfAborted();
      return otherwise;
    }
  }

  #now(): number {
    return Math.floor(this.#services.clock.now().getTime() / 1000);
  }

  async #fetch(
    issuer: ZitadelIssuer | string,
    key: string,
    attributes: Record<string, unknown>,
    outcome: { temporary: boolean; invalid: boolean },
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
      let text: string | undefined;
      let document: unknown;
      try {
        const signal = AbortSignal.timeout(this.#services.timeoutMs);
        response = await this.#services.fetch(address, {
          headers: { accept: "application/json" },
          redirect: "error",
          signal: options?.signal ? AbortSignal.any([options.signal, signal]) : signal,
        });
        attributes[ZitadelAttributes.statusCode] = response.status;
        text = response.ok ? await boundedText(response) : undefined;
      } catch (cause) {
        options?.signal?.throwIfAborted();
        outcome.temporary = true;
        throw new ZitadelAuthError("server_unavailable", {}, { cause });
      }
      if (text !== undefined) {
        let metadata: ZitadelServerMetadata;
        try {
          document = JSON.parse(text);
          metadata = parseServerMetadata(document, issuer);
        } catch (cause) {
          outcome.invalid = true;
          throw cause instanceof ZitadelAuthError
            ? cause
            : new ZitadelAuthError("server_unavailable", {}, { cause });
        }
        const entry: Kept = { until: this.#now() + freshSeconds, document };
        const stored = this.#services.cache.put(key, JSON.stringify(entry), keptSeconds, options);
        await this.#tolerate(stored, undefined, options);
        return metadata;
      }
      down ||= response.status >= 500 || response.status === 429;
    }
    outcome.temporary = down;
    outcome.invalid = !down;
    throw new ZitadelAuthError(down ? "server_unavailable" : "server_refused", {});
  }
}
