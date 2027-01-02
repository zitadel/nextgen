import type { ZitadelAccessToken } from "../credential/credential.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import {
  type ZitadelAlgorithm,
  type ZitadelClaims,
  type ZitadelPublicKey,
  type ZitadelSigner,
  ZitadelStandardAlgorithms,
  ZitadelThumbprint,
  base64Url,
} from "../jose/jose.ts";
import { type ZitadelCallOptions, type ZitadelClock, ZitadelMemoryCache } from "../port/port.ts";
import { ZitadelReplayGuard } from "./replay.ts";

/**
 * Adds a proof to a request. The nonce is the one that the server asked for.
 */
export interface ZitadelProofSender {
  prove(
    request: Request,
    token: ZitadelAccessToken | undefined,
    nonce: string | undefined,
    options?: ZitadelCallOptions,
  ): Promise<Request>;
}

/**
 * Checks the proof of a request.
 *
 * @throws ZitadelAuthError `proof_invalid` or `proof_repeated`.
 */
export interface ZitadelProofChecker {
  /**
   * The checker refuses a proof whose key is not the key that the `cnf` claim
   * of the token names. Only such a checker accepts a bound token.
   */
  readonly bindsKey?: boolean | undefined;

  /**
   * @returns headers for the answer to the caller.
   */
  check(request: Request, claims: ZitadelClaims, options?: ZitadelCallOptions): Promise<Headers>;
}

const maxBody = 1 << 20;
// The most parts that one signature covers, and the most bytes that are signed.
const maxComponents = 32;
const maxBase = 64 << 10;
const label = "sig1";
// A time of a signature: digits only.
const seconds = /^\d{1,15}$/;
const standard = "RFC 9421";

const httpAlgorithms: Readonly<Record<string, string>> = {
  RS256: "rsa-v1_5-sha256",
  ES256: "ecdsa-p256-sha256",
  ES384: "ecdsa-p384-sha384",
  EdDSA: "ed25519",
};

function invalid(): ZitadelAuthError {
  return new ZitadelAuthError("proof_invalid", {}, { standard });
}

const encoder = new TextEncoder();

function base64(bytes: Uint8Array): string {
  return btoa(Array.from(bytes, (byte) => String.fromCharCode(byte)).join(""));
}

/**
 * The body, up to 1 MiB. The request stays readable.
 */
// The methods whose body is signed also when it is empty.
const withBody = new Set(["POST", "PUT", "PATCH"]);

async function body(request: Request): Promise<Uint8Array | undefined> {
  if (request.body === null) {
    return undefined;
  }
  const reader = (request.clone().body as ReadableStream<Uint8Array>).getReader();
  const chunks: Uint8Array[] = [];
  let length = 0;
  for (;;) {
    const { done, value } = await reader.read();
    if (done) {
      break;
    }
    length += value.length;
    if (length > maxBody) {
      // Not awaited: the other copy of the stream still holds the body.
      void reader.cancel();
      throw invalid();
    }
    chunks.push(value);
  }
  const data = new Uint8Array(length);
  let at = 0;
  for (const chunk of chunks) {
    data.set(chunk, at);
    at += chunk.length;
  }
  return data;
}

async function contentDigest(data: Uint8Array): Promise<string> {
  const sum = await crypto.subtle.digest("SHA-256", data as Uint8Array<ArrayBuffer>);
  return `sha-256=:${base64(new Uint8Array(sum))}:`;
}

function component(request: Request, name: string): string | undefined {
  const url = new URL(request.url);
  switch (name) {
    case "@method":
      return request.method;
    case "@authority":
      return url.host.toLowerCase();
    case "@path":
      return url.pathname;
    case "@query":
      return `?${url.search.slice(1)}`;
    default:
      return name.startsWith("@") ? undefined : (request.headers.get(name)?.trim() ?? undefined);
  }
}

/**
 * The signed text of RFC 9421, or nothing when a named part is missing or the
 * text is too large.
 */
function signatureBase(
  request: Request,
  names: readonly string[],
  params: string,
): Uint8Array | undefined {
  let text = "";
  for (const name of names) {
    const value = component(request, name);
    if (value === undefined) {
      return undefined;
    }
    text += `${JSON.stringify(name)}: ${value}\n`;
    if (text.length > maxBase) {
      return undefined;
    }
  }
  const base = encoder.encode(`${text}"@signature-params": ${params}`);
  return base.length > maxBase ? undefined : base;
}

/**
 * Signs requests with HTTP message signatures, RFC 9421, and a content digest,
 * RFC 9530.
 *
 * @example
 * ```ts
 * const sender = new ZitadelHttpSignatureSender(signer);
 * const api = authorizedFetch(source, { proof: sender });
 * ```
 */
export class ZitadelHttpSignatureSender implements ZitadelProofSender {
  readonly #signer: ZitadelSigner;
  readonly #tag: string | undefined;
  readonly #clock: ZitadelClock | undefined;

  /**
   * @param options.tag names the purpose of the signatures.
   * @throws ZitadelAuthError `config_invalid`
   */
  constructor(
    signer: ZitadelSigner,
    options: {
      readonly tag?: string | undefined;
      readonly clock?: ZitadelClock | undefined;
    } = {},
  ) {
    if (signer === undefined) {
      throw new ZitadelAuthError("config_invalid", { field: "signer" });
    }
    this.#signer = signer;
    this.#tag = options.tag;
    this.#clock = options.clock;
  }

  /**
   * A copy of the request that carries the token and a signature over the
   * method, the address, the token and the body.
   */
  async prove(
    request: Request,
    token: ZitadelAccessToken | undefined,
    nonce: string | undefined,
    options?: ZitadelCallOptions,
  ): Promise<Request> {
    const data =
      (await body(request)) ?? (withBody.has(request.method) ? new Uint8Array() : undefined);
    const out = new Request(request.clone());
    const names = ["@method", "@authority", "@path", "@query"];
    if (token !== undefined) {
      out.headers.set("authorization", `Bearer ${token.reveal()}`);
      names.push("authorization");
    }
    if (data !== undefined) {
      out.headers.set("content-digest", await contentDigest(data));
      names.push("content-digest");
    }
    // A signer that reads its key on the first use has no public key before.
    await (this.#signer as { ready?(): Promise<void> }).ready?.();
    const key = this.#signer.publicKey();
    const algorithm = httpAlgorithms[key.algorithm];
    if (algorithm === undefined) {
      throw new ZitadelAuthError("config_invalid", { field: "signer" });
    }
    const created = Math.floor((this.#clock?.now() ?? new Date()).getTime() / 1000);
    // Without it, two equal requests of one second look like a replay.
    const once = nonce || base64Url(crypto.getRandomValues(new Uint8Array(16)));
    let params =
      `(${names.map((name) => JSON.stringify(name)).join(" ")});created=${created}` +
      `;keyid=${JSON.stringify(key.keyId ?? "")};alg=${JSON.stringify(algorithm)}`;
    params += `;nonce=${JSON.stringify(once)}`;
    if (this.#tag !== undefined) {
      params += `;tag=${JSON.stringify(this.#tag)}`;
    }
    const signed = signatureBase(out, names, params);
    if (signed === undefined) {
      throw new ZitadelAuthError("credential_failed", {});
    }
    let signature: Uint8Array;
    try {
      signature = await this.#signer.sign(signed, options);
    } catch (cause) {
      throw new ZitadelAuthError("credential_failed", {}, { cause });
    }
    out.headers.set("signature-input", `${label}=${params}`);
    out.headers.set("signature", `${label}=:${base64(signature)}:`);
    return out;
  }
}

function unquote(value: string): string | undefined {
  if (!value.startsWith('"')) {
    return value;
  }
  try {
    return JSON.parse(value) as string;
  } catch {
    return undefined;
  }
}

function parseInput(header: string | null):
  | {
      readonly raw: string;
      readonly names: readonly string[];
      readonly params: ReadonlyMap<string, string>;
    }
  | undefined {
  if (header === null || !header.startsWith(`${label}=(`)) {
    return undefined;
  }
  const raw = header.slice(label.length + 1);
  const end = raw.indexOf(")");
  if (end < 0) {
    return undefined;
  }
  const names: string[] = [];
  for (const item of raw.slice(1, end).split(" ").filter(Boolean)) {
    const name = item.startsWith('"') ? unquote(item) : undefined;
    if (name === undefined) {
      return undefined;
    }
    names.push(name);
  }
  // A name that is covered twice makes a large text from a small request.
  const distinct = new Set(names.map((name) => name.toLowerCase()));
  if (names.length > maxComponents || distinct.size !== names.length) {
    return undefined;
  }
  const params = new Map<string, string>();
  for (const item of raw
    .slice(end + 1)
    .replace(/^;/, "")
    .split(";")) {
    const at = item.indexOf("=");
    if (at < 0) {
      return undefined;
    }
    const value = item.slice(at + 1);
    const name = item.slice(0, at);
    // The times are numbers, so a quoted one stays as it is and is refused.
    const numeric = name === "created" || name === "expires";
    params.set(name, numeric ? value : (unquote(value) ?? value));
  }
  return { raw, names, params };
}

/**
 * Checks HTTP message signatures, RFC 9421.
 *
 * @example
 * ```ts
 * const orders = auth.resource(url, { proofs: [new ZitadelHttpSignatureChecker([partnerKey])] });
 * ```
 */
export class ZitadelHttpSignatureChecker implements ZitadelProofChecker {
  readonly bindsKey: boolean = true;
  readonly #keys: readonly ZitadelPublicKey[];
  readonly #algorithms: readonly ZitadelAlgorithm[];
  readonly #clock: ZitadelClock | undefined;
  readonly #maxAgeSeconds: number;
  readonly #replay: ZitadelReplayGuard | undefined;

  /**
   * @param keys the keys of the accepted senders.
   * @param options.maxAgeSeconds how old a signature can be. Default 60.
   * @param options.replay refuses a signature that was used before. Default: a
   * guard in the memory of the process. Several servers need one with a shared
   * cache. `false` turns the check off.
   * @throws ZitadelAuthError `config_invalid`
   */
  constructor(
    keys: readonly ZitadelPublicKey[],
    options: {
      readonly clock?: ZitadelClock | undefined;
      readonly maxAgeSeconds?: number | undefined;
      readonly replay?: ZitadelReplayGuard | false | undefined;
    } = {},
  ) {
    if (keys.length === 0) {
      throw new ZitadelAuthError("config_invalid", { field: "keys" });
    }
    this.#keys = [...keys];
    this.#algorithms = ZitadelStandardAlgorithms;
    this.#clock = options.clock;
    this.#maxAgeSeconds = options.maxAgeSeconds ?? 60;
    this.#replay =
      options.replay === false
        ? undefined
        : (options.replay ??
          new ZitadelReplayGuard(
            new ZitadelMemoryCache(options.clock && { clock: options.clock }),
          ));
  }

  /**
   * The signature must cover the method, the address, the token and the digest
   * of the body, which `POST`, `PUT` and `PATCH` need also when it is empty. A
   * multipart body and a body that was read before are refused.
   */
  async check(
    request: Request,
    claims: ZitadelClaims,
    options?: ZitadelCallOptions,
  ): Promise<Headers> {
    const input = parseInput(request.headers.get("signature-input"));
    if (input === undefined) {
      throw invalid();
    }
    // The parts of a form are read by others than this check, and a body that
    // was read is lost, so neither can be verified.
    const media = request.headers.get("content-type")?.trim().toLowerCase() ?? "";
    if (media.startsWith("multipart/") || request.bodyUsed) {
      throw invalid();
    }
    const data = (await body(request)) ?? new Uint8Array();
    const required = ["@method", "@authority", "@path", "@query"];
    if (request.headers.has("authorization")) {
      required.push("authorization");
    }
    // An empty body counts too, so that nobody can take a signed body away.
    if (
      data.length > 0 ||
      withBody.has(request.method) ||
      input.names.includes("content-digest") ||
      request.headers.has("content-digest")
    ) {
      required.push("content-digest");
      if (request.headers.get("content-digest") !== (await contentDigest(data))) {
        throw invalid();
      }
    }
    if (!required.every((name) => input.names.includes(name))) {
      throw invalid();
    }
    const now = (this.#clock?.now() ?? new Date()).getTime() / 1000;
    const created = input.params.get("created") ?? "";
    if (!(seconds.test(created) && Math.abs(now - Number(created)) <= this.#maxAgeSeconds)) {
      throw invalid();
    }
    // The signer can end its signature earlier (RFC 9421 section 2.3).
    const expires = input.params.get("expires");
    if (expires !== undefined && !(seconds.test(expires) && now <= Number(expires))) {
      throw invalid();
    }
    const header = request.headers.get("signature") ?? "";
    const found = /^sig1=:([A-Za-z0-9+/=]+):?$/.exec(header);
    const signed = signatureBase(request, input.names, input.raw);
    if (found?.[1] === undefined || signed === undefined) {
      throw invalid();
    }
    let signature: Uint8Array;
    try {
      signature = Uint8Array.from(atob(found[1]), (char) => char.charCodeAt(0));
    } catch {
      throw invalid();
    }
    const keyId = input.params.get("keyid");
    for (const key of this.#keys) {
      if (keyId && key.keyId !== keyId) {
        continue;
      }
      const algorithm = this.#algorithms.find((one) => one.name === key.algorithm);
      if (algorithm === undefined || !(await algorithm.verify(key, signed, signature))) {
        continue;
      }
      // A bound token counts only with the key that it names.
      const bound = claims.cnf as { readonly jkt?: unknown } | undefined;
      if (bound !== undefined && bound?.jkt !== (await ZitadelThumbprint.of(key))) {
        continue;
      }
      // The signed data, not the signature: an ECDSA signature has a second valid form.
      const first = await this.#replay?.first(
        "signature",
        new TextDecoder().decode(signed),
        // One second more than the window, so that its last moment counts too.
        2 * this.#maxAgeSeconds + 1,
        options,
      );
      if (first === false) {
        throw new ZitadelAuthError("proof_repeated", {}, { standard });
      }
      return new Headers();
    }
    throw invalid();
  }
}
