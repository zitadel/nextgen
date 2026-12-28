import { ZitadelAuthError } from "../failure/failure.ts";
import { ZitadelKeyId } from "../identifier/identifier.ts";
import { type ZitadelCallOptions, type ZitadelClock, systemClock } from "../port/port.ts";

const encoder = new TextEncoder();

// A byte order mark is kept, so that JSON text which starts with one is refused.
const decoder = new TextDecoder("utf-8", { fatal: true, ignoreBOM: true });

// The largest time in seconds that is read, as in each Zitadel library.
const maxSeconds = 1e15;

function isTime(value: unknown): value is number {
  return typeof value === "number" && Math.abs(value) < maxSeconds;
}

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
 * @throws Error if the text is not canonical base64url: no padding, no white space
 *   and no unused bits, so that one value has one text.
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
  const bytes = Uint8Array.from(binary, (char) => char.charCodeAt(0));
  if (base64Url(bytes) !== value) {
    throw new Error("not base64url");
  }
  return bytes;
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

// The smallest RSA key that is accepted, RFC 8725.
function requireStrength(key: CryptoKey): void {
  const { modulusLength } = key.algorithm as Partial<RsaHashedKeyAlgorithm>;
  if (modulusLength !== undefined && modulusLength < 2048) {
    throw new Error("RSA key is too short");
  }
}

/**
 * True for a public key in the one form that each Zitadel library reads: no private
 * member, canonical base64url, coordinates of the length of the curve and an RSA
 * exponent that is odd, from 3 up to the largest signed 32-bit number.
 *
 * @internal
 */
export function usableJwk(jwk: JsonWebKey): boolean {
  if (["d", "p", "q", "dp", "dq", "qi", "oth", "k"].some((name) => name in jwk)) {
    return false;
  }
  try {
    const size = (value: unknown): number => fromBase64Url(value as string).length;
    if (jwk.kty === "RSA") {
      const e = fromBase64Url(jwk.e as string).reduce((sum, byte) => sum * 256 + byte, 0);
      return size(jwk.n) > 0 && e >= 3 && e <= 0x7fff_ffff && e % 2 === 1;
    }
    if (jwk.kty === "EC") {
      const length = { "P-256": 32, "P-384": 48, "P-521": 66 }[jwk.crv as string];
      return size(jwk.x) === length && size(jwk.y) === length;
    }
    return jwk.kty === "OKP" && size(jwk.x) === 32;
  } catch {
    return false;
  }
}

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
        if (!usableJwk(jwk)) {
          return false;
        }
        const imported = await crypto.subtle.importKey("jwk", jwk, found.key, false, ["verify"]);
        requireStrength(imported);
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

async function privateKey(
  pem: string,
  params: Parameters["key"],
  extractable: boolean,
  usage: KeyUsage,
): Promise<CryptoKey> {
  const body = toPkcs8(pem)
    .replace(/^-----BEGIN PRIVATE KEY-----/, "")
    .replace(/-----END PRIVATE KEY-----$/, "");
  const der = Uint8Array.from(atob(body.replace(/\s/g, "")), (char) => char.charCodeAt(0));
  const key = await crypto.subtle.importKey("pkcs8", der, params, extractable, [usage]);
  requireStrength(key);
  return key;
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
      const { key: params } = parameters[this.#algorithm] as Parameters;
      const key = await privateKey(this.#pem, params, true, "sign");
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
      file = (JSON.parse(content) ?? {}) as typeof file;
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

function keyAgreementInput(
  secret: Uint8Array,
  header: Readonly<Record<string, unknown>>,
): Uint8Array<ArrayBuffer> {
  // The Concat KDF of RFC 7518 section 4.6, one round for a key of 256 bits.
  const number = (value: number): number[] => [24, 16, 8, 0].map((n) => (value >>> n) & 255);
  const sized = (value: Uint8Array): number[] => [...number(value.length), ...value];
  const party = (name: string): Uint8Array => {
    const value = header[name];
    if (!(name in header)) {
      return new Uint8Array();
    }
    if (typeof value !== "string") {
      throw new Error("not text");
    }
    return fromBase64Url(value);
  };
  return Uint8Array.from([
    ...number(1),
    ...secret,
    ...sized(encoder.encode("ECDH-ES+A256KW")),
    ...sized(party("apu")),
    ...sized(party("apv")),
    ...number(256),
  ]);
}

async function contentKey(
  key: CryptoKey,
  header: Readonly<Record<string, unknown>>,
  wrapped: Uint8Array<ArrayBuffer>,
): Promise<CryptoKey> {
  if (header.alg === "RSA-OAEP-256" && key.algorithm.name === "RSA-OAEP") {
    const raw = await crypto.subtle.decrypt({ name: "RSA-OAEP" }, key, wrapped);
    if (raw.byteLength !== 32) {
      throw new Error("content key");
    }
    return crypto.subtle.importKey("raw", raw, "AES-GCM", false, ["decrypt"]);
  }
  const epk = header.epk as JsonWebKey | null | undefined;
  if (
    header.alg !== "ECDH-ES+A256KW" ||
    key.algorithm.name !== "ECDH" ||
    epk?.kty !== "EC" ||
    epk.crv !== "P-256" ||
    "d" in epk ||
    typeof epk.x !== "string" ||
    typeof epk.y !== "string" ||
    fromBase64Url(epk.x).length !== 32 ||
    fromBase64Url(epk.y).length !== 32 ||
    wrapped.length !== 40
  ) {
    throw new Error("algorithm");
  }
  // The import refuses a point that is not on the curve.
  const peer = await crypto.subtle.importKey(
    "jwk",
    { kty: "EC", crv: "P-256", x: epk.x, y: epk.y },
    { name: "ECDH", namedCurve: "P-256" },
    false,
    [],
  );
  const secret = await crypto.subtle.deriveBits({ name: "ECDH", public: peer }, key, 256);
  const input = keyAgreementInput(new Uint8Array(secret), header);
  const kek = await crypto.subtle.importKey(
    "raw",
    await crypto.subtle.digest("SHA-256", input),
    "AES-KW",
    false,
    ["unwrapKey"],
  );
  return crypto.subtle.unwrapKey("raw", wrapped, kek, "AES-KW", "AES-GCM", false, ["decrypt"]);
}

// Only these four characters are removed, as in each Zitadel library.
function unpadded(token: string): string {
  const space = " \t\r\n";
  let start = 0;
  let end = token.length;
  while (start < end && space.includes(token.charAt(start))) {
    start += 1;
  }
  while (end > start && space.includes(token.charAt(end - 1))) {
    end -= 1;
  }
  return token.slice(start, end);
}

/**
 * Opens a JWE with a PEM private key: `RSA-OAEP-256` with an RSA key of at least 2048
 * bits, or `ECDH-ES+A256KW` with a P-256 key, each with `A256GCM`.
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
    if (
      !pem.includes("PRIVATE KEY") ||
      !["RSA-OAEP-256", "ECDH-ES+A256KW"].includes(this.#algorithm)
    ) {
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
      await decrypter.#key();
    } catch (cause) {
      throw new ZitadelAuthError("config_invalid", { field: "decrypter" }, { cause });
    }
    return decrypter;
  }

  async decrypt(token: string, options?: ZitadelCallOptions): Promise<string> {
    options?.signal?.throwIfAborted();
    try {
      // 1. Five parts, each in canonical base64url.
      const parts = unpadded(token).split(".");
      if (parts.length !== 5) {
        throw new Error("malformed");
      }
      const [, wrapped, iv, ciphertext, tag] = parts.map(fromBase64Url) as [
        Uint8Array<ArrayBuffer>,
        Uint8Array<ArrayBuffer>,
        Uint8Array<ArrayBuffer>,
        Uint8Array<ArrayBuffer>,
        Uint8Array<ArrayBuffer>,
      ];
      // 2. The header.
      const protectedHeader = parts[0] as string;
      const header = record(protectedHeader);
      if (
        "crit" in header ||
        "zip" in header ||
        header.enc !== "A256GCM" ||
        iv.length !== 12 ||
        tag.length !== 16
      ) {
        throw new Error("header");
      }
      // 3. The content key.
      const content = await contentKey(await this.#key(), header, wrapped);
      // 4. The content, with the header as additional data.
      const plain = await crypto.subtle.decrypt(
        { name: "AES-GCM", iv, additionalData: encoder.encode(protectedHeader) },
        content,
        Uint8Array.from([...ciphertext, ...tag]),
      );
      return decoder.decode(plain);
    } catch (cause) {
      throw new ZitadelAuthError("token_invalid", {}, { cause });
    }
  }

  #key(): Promise<CryptoKey> {
    return this.#algorithm === "RSA-OAEP-256"
      ? privateKey(this.#pem, { name: "RSA-OAEP", hash: "SHA-256" }, false, "decrypt")
      : privateKey(this.#pem, { name: "ECDH", namedCurve: "P-256" }, false, "deriveBits");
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
 * Whether the header of a token names one of these types, in any case, or none.
 * Use it only after the token was verified.
 * @internal
 */
export function hasTypeOrNone(token: string, types: readonly string[]): boolean {
  const { typ } = record(token.split(".")[0] ?? "");
  return typ === undefined || (typeof typ === "string" && types.includes(mediaType(typ)));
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
    if (
      found === undefined ||
      found.name === "none" ||
      found.name.startsWith("HS") ||
      "crit" in header
    ) {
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
    if (exp === undefined ? want.requireExpiry !== false : !isTime(exp)) {
      throw invalid("exp");
    }
    if (typeof exp === "number" && now >= exp + this.#leewaySeconds) {
      throw new ZitadelAuthError("token_expired", {});
    }
    if (nbf !== undefined && (!isTime(nbf) || now < nbf - this.#leewaySeconds)) {
      throw invalid("nbf");
    }
    if (iat !== undefined && (!isTime(iat) || now < iat - this.#leewaySeconds)) {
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
