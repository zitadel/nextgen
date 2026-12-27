import { compactDecrypt, importPKCS8 } from "jose";
import { ZitadelAuthError } from "../failure/failure.ts";
import { ZitadelKeyId } from "../identifier/identifier.ts";
import { type ZitadelCallOptions, type ZitadelClock, systemClock } from "../port/port.ts";

const encoder = new TextEncoder();

const decoder = new TextDecoder("utf-8", { fatal: true });

/**
 * Encodes bytes or text as unpadded base64url.
 *
 * @example
 * ```ts
 * const text = base64Url(bytes);
 * ```
 */
export function base64Url(value: Uint8Array | string): string {
  const bytes = typeof value === "string" ? encoder.encode(value) : value;
  let binary = "";
  for (const byte of bytes) {
    binary += String.fromCharCode(byte);
  }
  return btoa(binary).replaceAll("+", "-").replaceAll("/", "_").replace(/=+$/, "");
}

/**
 * Decodes unpadded base64url.
 *
 * @throws Error if the text is not base64url.
 *
 * @example
 * ```ts
 * const bytes = fromBase64Url(text);
 * ```
 */
export function fromBase64Url(value: string): Uint8Array<ArrayBuffer> {
  if (!/^[A-Za-z0-9_-]*$/.test(value)) {
    throw new Error("not base64url");
  }
  const binary = atob(value.replaceAll("-", "+").replaceAll("_", "/"));
  return Uint8Array.from(binary, (char) => char.charCodeAt(0));
}

/**
 * One public key with its algorithm and key ID, RFC 7517.
 */
export interface ZitadelPublicKey {
  readonly jwk: Readonly<JsonWebKey>;
  readonly algorithm: string;
  readonly keyId?: ZitadelKeyId | undefined;
}

/**
 * Signs bytes, also with a key in an external key service.
 */
export interface ZitadelSigner {
  sign(data: Uint8Array, options?: ZitadelCallOptions): Promise<Uint8Array>;

  publicKey(): ZitadelPublicKey;
}

/**
 * One signature type.
 */
export interface ZitadelAlgorithm {
  readonly name: string;

  verify(key: ZitadelPublicKey, data: Uint8Array, signature: Uint8Array): Promise<boolean>;
}

/**
 * Opens an encrypted body, RFC 7516.
 */
export interface ZitadelDecrypter {
  decrypt(token: string, options?: ZitadelCallOptions): Promise<string>;
}

interface Parameters {
  readonly key: RsaHashedImportParams | EcKeyImportParams | Algorithm;
  readonly use: AlgorithmIdentifier | RsaPssParams | EcdsaParams;
}

const parameters: Readonly<Record<string, Parameters>> = {
  RS256: { key: { name: "RSASSA-PKCS1-v1_5", hash: "SHA-256" }, use: "RSASSA-PKCS1-v1_5" },
  PS256: { key: { name: "RSA-PSS", hash: "SHA-256" }, use: { name: "RSA-PSS", saltLength: 32 } },
  ES256: { key: { name: "ECDSA", namedCurve: "P-256" }, use: { name: "ECDSA", hash: "SHA-256" } },
  ES384: { key: { name: "ECDSA", namedCurve: "P-384" }, use: { name: "ECDSA", hash: "SHA-384" } },
  EdDSA: { key: { name: "Ed25519" }, use: { name: "Ed25519" } },
};

function algorithm(name: string): ZitadelAlgorithm {
  const found = parameters[name] as Parameters;
  return Object.freeze({
    name,
    async verify(key: ZitadelPublicKey, data: Uint8Array, signature: Uint8Array): Promise<boolean> {
      if (key.algorithm !== name) {
        return false;
      }
      try {
        const { alg: _alg, use: _use, key_ops: _ops, ...jwk } = key.jwk;
        const imported = await crypto.subtle.importKey("jwk", jwk, found.key, false, ["verify"]);
        return await crypto.subtle.verify(
          found.use,
          imported,
          signature as Uint8Array<ArrayBuffer>,
          data as Uint8Array<ArrayBuffer>,
        );
      } catch {
        return false;
      }
    },
  });
}

/**
 * RS256, PS256, ES256, ES384 and EdDSA. `none` and HMAC are never accepted.
 */
export const ZitadelStandardAlgorithms: readonly ZitadelAlgorithm[] = Object.freeze(
  Object.keys(parameters).map(algorithm),
);

function der(tag: number, ...parts: readonly Uint8Array[]): Uint8Array<ArrayBuffer> {
  const length = parts.reduce((total, part) => total + part.length, 0);
  const size: number[] = [];
  if (length >= 128) {
    for (let rest = length; rest > 0; rest = Math.floor(rest / 256)) {
      size.unshift(rest % 256);
    }
    size.unshift(128 + size.length);
  } else {
    size.push(length);
  }
  const out = new Uint8Array(1 + size.length + length);
  out.set([tag, ...size]);
  let at = 1 + size.length;
  for (const part of parts) {
    out.set(part, at);
    at += part.length;
  }
  return out;
}

/**
 * WebCrypto reads PKCS#8 only, and ZITADEL key files hold PKCS#1 RSA keys.
 */
function toPkcs8(pem: string): string {
  if (!pem.includes("BEGIN RSA PRIVATE KEY")) {
    return pem.trim();
  }
  const body = atob(pem.replace(/-----[^-]+-----|\s/g, ""));
  const pkcs1 = Uint8Array.from(body, (char) => char.charCodeAt(0));
  const rsa = der(0x30, der(0x06, Uint8Array.of(42, 134, 72, 134, 247, 13, 1, 1, 1)), der(0x05));
  const wrapped = der(0x30, der(0x02, Uint8Array.of(0)), rsa, der(0x04, pkcs1));
  return `-----BEGIN PRIVATE KEY-----\n${btoa(String.fromCharCode(...wrapped))}\n-----END PRIVATE KEY-----`;
}

/**
 * A signer from a PEM private key. The key is read on the first use.
 *
 * @example
 * ```ts
 * const signer = new ZitadelPemSigner(pem, { algorithm: "ES256", keyId: ZitadelKeyId.from("1") });
 * ```
 */
export class ZitadelPemSigner implements ZitadelSigner {
  readonly #pem: string;
  readonly #algorithm: string;
  readonly #keyId: ZitadelKeyId | undefined;
  #loaded: Promise<CryptoKey> | undefined;
  #public: ZitadelPublicKey | undefined;

  constructor(
    pem: string,
    options: {
      readonly algorithm?: string | undefined;
      readonly keyId?: ZitadelKeyId | undefined;
    } = {},
  ) {
    this.#pem = pem;
    this.#algorithm = options.algorithm ?? "RS256";
    this.#keyId = options.keyId;
    if (!pem.includes("PRIVATE KEY") || parameters[this.#algorithm] === undefined) {
      throw new ZitadelAuthError("config_invalid", { field: "signer" });
    }
  }

  /**
   * A signer whose key is read now, so that a wrong key fails at start.
   *
   * @throws ZitadelAuthError `config_invalid`
   */
  static async fromPem(
    pem: string,
    options: ConstructorParameters<typeof ZitadelPemSigner>[1] = {},
  ): Promise<ZitadelPemSigner> {
    const signer = new ZitadelPemSigner(pem, options);
    await signer.ready();
    return signer;
  }

  async sign(data: Uint8Array, options?: ZitadelCallOptions): Promise<Uint8Array> {
    options?.signal?.throwIfAborted();
    const key = await this.#load();
    const use = (parameters[this.#algorithm] as Parameters).use;
    return new Uint8Array(await crypto.subtle.sign(use, key, data as Uint8Array<ArrayBuffer>));
  }

  /**
   * The public part of the key.
   *
   * @throws ZitadelAuthError `config_invalid` before {@link ZitadelPemSigner.ready} or a first signature.
   */
  publicKey(): ZitadelPublicKey {
    if (this.#public === undefined) {
      throw new ZitadelAuthError("config_invalid", { field: "signer" });
    }
    return this.#public;
  }

  /**
   * Reads the key now, so that {@link ZitadelPemSigner.publicKey} works before a signature.
   */
  async ready(): Promise<void> {
    await this.#load();
  }

  #load(): Promise<CryptoKey> {
    this.#loaded ??= this.#import();
    return this.#loaded;
  }

  async #import(): Promise<CryptoKey> {
    try {
      const key = await importPKCS8(toPkcs8(this.#pem), this.#algorithm, { extractable: true });
      const full = await crypto.subtle.exportKey("jwk", key);
      const { d: _d, p: _p, q: _q, dp: _dp, dq: _dq, qi: _qi, key_ops: _o, ext: _e, ...jwk } = full;
      this.#public = Object.freeze({
        jwk: Object.freeze({ ...jwk, alg: this.#algorithm }),
        algorithm: this.#algorithm,
        keyId: this.#keyId,
      });
      return key;
    } catch (cause) {
      throw new ZitadelAuthError("config_invalid", { field: "signer" }, { cause });
    }
  }
}

/**
 * A signer from the JSON key file of a ZITADEL service account or application.
 * `open` in `@zitadel/auth/node` reads the file from disk.
 *
 * @example
 * ```ts
 * const signer = new ZitadelKeyFileSigner(content);
 * ```
 */
export class ZitadelKeyFileSigner extends ZitadelPemSigner {
  /**
   * The `userId` of a service account, or the `clientId` of an application.
   */
  readonly subject: string;

  constructor(content: string) {
    let file: { key?: unknown; keyId?: unknown; userId?: unknown; clientId?: unknown };
    try {
      file = JSON.parse(content) as typeof file;
    } catch {
      file = {};
    }
    const subject = file.userId ?? file.clientId;
    if (
      typeof file.key !== "string" ||
      typeof file.keyId !== "string" ||
      typeof subject !== "string"
    ) {
      throw new ZitadelAuthError("config_invalid", { field: "keyFile" });
    }
    super(file.key, { algorithm: "RS256", keyId: ZitadelKeyId.from(file.keyId) });
    this.subject = subject;
  }
}

/**
 * Opens a JWE with a PEM private key.
 *
 * @example
 * ```ts
 * const decrypter = await ZitadelPemDecrypter.fromPem(pem);
 * ```
 */
export class ZitadelPemDecrypter implements ZitadelDecrypter {
  readonly #pem: string;
  readonly #algorithm: string;

  constructor(pem: string, options: { readonly algorithm?: string | undefined } = {}) {
    this.#pem = pem;
    this.#algorithm = options.algorithm ?? "RSA-OAEP-256";
    if (!pem.includes("PRIVATE KEY")) {
      throw new ZitadelAuthError("config_invalid", { field: "decrypter" });
    }
  }

  /**
   * A decrypter whose key is read now, so that a wrong key fails at start.
   *
   * @throws ZitadelAuthError `config_invalid`
   */
  static async fromPem(
    pem: string,
    options: ConstructorParameters<typeof ZitadelPemDecrypter>[1] = {},
  ): Promise<ZitadelPemDecrypter> {
    const decrypter = new ZitadelPemDecrypter(pem, options);
    try {
      await importPKCS8(toPkcs8(pem), decrypter.#algorithm);
    } catch (cause) {
      throw new ZitadelAuthError("config_invalid", { field: "decrypter" }, { cause });
    }
    return decrypter;
  }

  async decrypt(token: string, options?: ZitadelCallOptions): Promise<string> {
    options?.signal?.throwIfAborted();
    try {
      const key = await importPKCS8(toPkcs8(this.#pem), this.#algorithm);
      const { plaintext } = await compactDecrypt(token, key, {
        keyManagementAlgorithms: ["RSA-OAEP-256", "ECDH-ES+A256KW"],
        contentEncryptionAlgorithms: ["A256GCM"],
      });
      return decoder.decode(plaintext);
    } catch (cause) {
      throw new ZitadelAuthError("token_invalid", {}, { cause });
    }
  }
}

/**
 * The checked content of a token.
 */
export type ZitadelClaims = Readonly<Record<string, unknown>>;

/**
 * What {@link ZitadelJwt.verify} requires of a token.
 */
export interface ZitadelJwtExpectation {
  readonly issuer?: string | undefined;
  /**
   * At least one of these must be in `aud`.
   */
  readonly audiences?: readonly string[] | undefined;
  /**
   * Accepted `typ` headers, compared without case and without `application/`.
   */
  readonly types?: readonly string[] | undefined;
  /**
   * The `exp` claim must be present. Default true.
   */
  readonly requireExpiry?: boolean | undefined;
}

function invalid(reason: string): ZitadelAuthError {
  return new ZitadelAuthError("token_invalid", {}, { cause: new Error(reason) });
}

function record(value: string): Record<string, unknown> {
  const parsed: unknown = JSON.parse(decoder.decode(fromBase64Url(value)));
  if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) {
    throw new Error("not an object");
  }
  return parsed as Record<string, unknown>;
}

function mediaType(value: string): string {
  return value.toLowerCase().replace(/^application\//, "");
}

/**
 * Creates and checks a signed JWT, RFC 7519.
 *
 * @example
 * ```ts
 * const claims = await new ZitadelJwt({ clock }).verify(token, keys);
 * ```
 */
export class ZitadelJwt {
  readonly #algorithms: readonly ZitadelAlgorithm[];
  readonly #clock: ZitadelClock;
  readonly #leewaySeconds: number;

  constructor(
    options: {
      readonly algorithms?: readonly ZitadelAlgorithm[] | undefined;
      readonly clock?: ZitadelClock | undefined;
      readonly leewaySeconds?: number | undefined;
    } = {},
  ) {
    this.#algorithms = options.algorithms ?? ZitadelStandardAlgorithms;
    this.#clock = options.clock ?? systemClock;
    this.#leewaySeconds = options.leewaySeconds ?? 60;
  }

  /**
   * True if the text has the form of a signed JWT, so an opaque token is not one.
   */
  static looksLike(token: string): boolean {
    return /^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$/.test(token);
  }

  /**
   * The claims without any check. Use it only to choose what to check next.
   */
  static peek(token: string): ZitadelClaims {
    try {
      return record(token.split(".")[1] ?? "");
    } catch {
      throw invalid("malformed");
    }
  }

  async sign(
    claims: ZitadelClaims,
    signer: ZitadelSigner,
    header: Readonly<Record<string, unknown>> = {},
    options?: ZitadelCallOptions,
  ): Promise<string> {
    if ("ready" in signer) {
      await (signer as ZitadelPemSigner).ready();
    }
    const key = signer.publicKey();
    const head = {
      typ: "JWT",
      ...header,
      alg: key.algorithm,
      ...(key.keyId && { kid: key.keyId }),
    };
    const input = `${base64Url(JSON.stringify(head))}.${base64Url(JSON.stringify(claims))}`;
    return `${input}.${base64Url(await signer.sign(encoder.encode(input), options))}`;
  }

  /**
   * Checks the signature, the times, and what the expectation names.
   *
   * @param keys gives the candidate keys for the `kid` of the token.
   * @throws ZitadelAuthError `token_invalid` or `token_expired`.
   */
  async verify(
    token: string,
    keys: (
      keyId: string | undefined,
    ) => Promise<readonly ZitadelPublicKey[]> | readonly ZitadelPublicKey[],
    want: ZitadelJwtExpectation = {},
  ): Promise<ZitadelClaims> {
    const [head, body, signature, ...rest] = token.split(".");
    if (head === undefined || body === undefined || signature === undefined || rest.length > 0) {
      throw invalid("malformed");
    }
    let header: Record<string, unknown>;
    let claims: Record<string, unknown>;
    let bytes: Uint8Array<ArrayBuffer>;
    try {
      header = record(head);
      claims = record(body);
      bytes = fromBase64Url(signature);
    } catch {
      throw invalid("malformed");
    }
    const found = this.#algorithms.find((candidate) => candidate.name === header.alg);
    if (found === undefined || header.crit !== undefined) {
      throw invalid("algorithm");
    }
    const kid = typeof header.kid === "string" ? header.kid : undefined;
    let verified = false;
    for (const key of await keys(kid)) {
      if (
        (kid === undefined || key.keyId === undefined || key.keyId === kid) &&
        (await found.verify(key, encoder.encode(`${head}.${body}`), bytes))
      ) {
        verified = true;
        break;
      }
    }
    if (!verified) {
      throw invalid("signature");
    }
    this.#check(header, claims, want);
    return Object.freeze(claims);
  }

  #check(
    header: Record<string, unknown>,
    claims: Record<string, unknown>,
    want: ZitadelJwtExpectation,
  ): void {
    const now = this.#clock.now().getTime() / 1000;
    const { exp, nbf, iat, iss, aud } = claims;
    if (exp === undefined ? want.requireExpiry !== false : typeof exp !== "number") {
      throw invalid("exp");
    }
    if (typeof exp === "number" && now >= exp + this.#leewaySeconds) {
      throw new ZitadelAuthError("token_expired", {});
    }
    if (nbf !== undefined && (typeof nbf !== "number" || now < nbf - this.#leewaySeconds)) {
      throw invalid("nbf");
    }
    if (iat !== undefined && (typeof iat !== "number" || now < iat - this.#leewaySeconds)) {
      throw invalid("iat");
    }
    if (want.types !== undefined) {
      const type = typeof header.typ === "string" ? mediaType(header.typ) : "";
      if (!want.types.map(mediaType).includes(type)) {
        throw invalid("typ");
      }
    }
    if (want.issuer !== undefined && iss !== want.issuer) {
      throw invalid("iss");
    }
    if (want.audiences !== undefined) {
      const list: readonly unknown[] = Array.isArray(aud) ? aud : [aud];
      if (!want.audiences.some((value) => list.includes(value))) {
        throw invalid("aud");
      }
    }
  }
}

/**
 * The fingerprint of a public key, RFC 7638.
 */
async function thumbprint(key: ZitadelPublicKey): Promise<string> {
  const jwk = key.jwk as Record<string, unknown>;
  const members: Readonly<Record<string, readonly string[]>> = {
    RSA: ["e", "kty", "n"],
    EC: ["crv", "kty", "x", "y"],
    OKP: ["crv", "kty", "x"],
  };
  const names = members[String(jwk.kty)];
  if (names === undefined) {
    throw new ZitadelAuthError("config_invalid", { field: "key" });
  }
  const json = JSON.stringify(Object.fromEntries(names.map((name) => [name, jwk[name]])));
  return base64Url(new Uint8Array(await crypto.subtle.digest("SHA-256", encoder.encode(json))));
}

/**
 * The fingerprint of a public key, RFC 7638.
 *
 * @example
 * ```ts
 * const print = await ZitadelThumbprint.of(signer.publicKey());
 * ```
 */
export const ZitadelThumbprint: { of(key: ZitadelPublicKey): Promise<string> } = Object.freeze({
  of: thumbprint,
});
