/**
 * DPoP (RFC 9449), and how a token and the way it was sent fit together. The
 * resource guard, the API guards and the MCP gate share the second part.
 */
import type { ZitadelAccessToken } from "../credential/credential.ts";
import type { ZitadelSealer } from "../credential/sealer.ts";
import {
  ZitadelAuthError,
  ZitadelChallenge,
  type ZitadelChallengeFields,
  type ZitadelErrorCode,
} from "../failure/failure.ts";
import {
  base64Url,
  fromBase64Url,
  ZitadelJwt,
  type ZitadelClaims,
  type ZitadelPublicKey,
  type ZitadelSigner,
  ZitadelStandardAlgorithms,
  ZitadelThumbprint,
  usableJwk,
} from "../jose/jose.ts";
import { type ZitadelCallOptions, type ZitadelClock, systemClock } from "../port/port.ts";
import type { ZitadelReplayGuard } from "./replay.ts";
import type { ZitadelProofChecker, ZitadelProofSender } from "./signature.ts";

const proofType = "dpop+jwt";
const noncePurpose = "dpop-nonce";
// The most that the MCP DPoP profile allows.
const maxWindowSeconds = 5 * 60;
// A proof with an RSA key of 4096 bits fits.
const maxProof = 4 * 1024;
const defaultProofsPerUser = 5000;
const defaultAlgorithms: readonly string[] = ["RS256", "PS256", "ES256", "ES384", "EdDSA"];
const privateMembers = ["d", "p", "q", "dp", "dq", "qi", "oth", "k"];
// The members of a public key, per key type.
const publicMembers: Readonly<Record<string, readonly string[]>> = {
  RSA: ["kty", "n", "e"],
  EC: ["kty", "crv", "x", "y"],
  OKP: ["kty", "crv", "x"],
};
const senderKeys: Readonly<Record<string, readonly [string, string]>> = {
  ES256: ["EC", "P-256"],
  EdDSA: ["OKP", "Ed25519"],
};

const encoder = new TextEncoder();
const decoder = new TextDecoder("utf-8", { fatal: true, ignoreBOM: true });

type ErrorName = "invalid_dpop_proof" | "invalid_token" | "use_dpop_nonce";

/**
 * A refusal with the error name that the challenge tells. A new nonce goes with
 * it, so that the caller can try again.
 */
function refused(
  name: ErrorName,
  code: "proof_invalid" | "proof_repeated" = "proof_invalid",
  headers?: Headers,
): ZitadelAuthError {
  const error = new ZitadelAuthError(code, {}, { serverError: name, standard: "RFC 9449" });
  if (headers !== undefined) {
    Object.defineProperty(error, "headers", { value: headers });
  }
  return error;
}

async function sha256(text: string): Promise<string> {
  const sum = await crypto.subtle.digest("SHA-256", encoder.encode(text));
  return base64Url(new Uint8Array(sum));
}

const unreserved = /^[A-Za-z0-9\-_.~$&+=:@]$/;

/**
 * One segment of a path, escaped in one way.
 */
function segment(value: string): string {
  let out = "";
  for (let at = 0; at < value.length; at++) {
    let char = value[at] as string;
    if (char === "%") {
      const hex = value.slice(at + 1, at + 3);
      if (!/^[0-9A-Fa-f]{2}$/.test(hex)) {
        return value;
      }
      char = String.fromCharCode(Number.parseInt(hex, 16));
      at += 2;
    }
    out += unreserved.test(char)
      ? char
      : `%${char.charCodeAt(0).toString(16).toUpperCase().padStart(2, "0")}`;
  }
  return out;
}

/**
 * An address as two addresses of one resource compare equal (RFC 3986 6.2.2 and
 * 6.2.3): scheme and host in lower case, no default port, "/" for an empty
 * path, and one way to escape each segment, so that an escaped slash stays
 * apart from a slash. Query and fragment go (RFC 9449 4.3).
 */
function canonicalTarget(url: URL): string {
  return `${url.protocol}//${url.host.toLowerCase()}${url.pathname.split("/").map(segment).join("/")}`;
}

/**
 * The public members of a key, or nothing for a key that has a private one.
 */
function publicJwk(value: unknown): JsonWebKey | undefined {
  if (typeof value !== "object" || value === null || Array.isArray(value)) {
    return undefined;
  }
  const members = value as Record<string, unknown>;
  const names = publicMembers[String(members.kty)];
  if (names === undefined || privateMembers.some((name) => Object.hasOwn(members, name))) {
    return undefined;
  }
  if (!names.every((name) => typeof members[name] === "string")) {
    return undefined;
  }
  const jwk = Object.fromEntries(names.map((name) => [name, members[name]])) as JsonWebKey;
  return usableJwk(jwk) ? jwk : undefined;
}

interface SenderKey {
  readonly algorithm: string;
  readonly jwk: JsonWebKey;
}

function senderKey(key: ZitadelPublicKey): SenderKey {
  const want = senderKeys[key.algorithm];
  const {
    alg: _alg,
    key_ops: _ops,
    ext: _ext,
    use: _use,
    kid: _kid,
    ...rest
  } = key.jwk as Record<string, unknown>;
  const jwk = publicJwk(rest);
  if (want === undefined || jwk?.kty !== want[0] || jwk.crv !== want[1]) {
    throw new ZitadelAuthError("config_invalid", { field: "dpop" });
  }
  return { algorithm: key.algorithm, jwk };
}

/**
 * Signs a DPoP proof for each request (RFC 9449). The tokens are bound to its
 * key, which is ES256 or EdDSA.
 *
 * @example
 * ```ts
 * const sender = new ZitadelDPoPSender(await ZitadelPemSigner.fromPem(pem, { algorithm: "ES256" }));
 * const api = authorizedFetch(source, { proof: sender });
 * ```
 */
export class ZitadelDPoPSender implements ZitadelProofSender {
  readonly #signer: ZitadelSigner;
  readonly #clock: ZitadelClock;
  #key: Promise<SenderKey> | undefined;

  /**
   * A key that is only read on its first use is checked then.
   *
   * @throws ZitadelAuthError `config_invalid`
   */
  constructor(signer: ZitadelSigner, options: { readonly clock?: ZitadelClock | undefined } = {}) {
    if (typeof signer?.publicKey !== "function") {
      throw new ZitadelAuthError("config_invalid", { field: "dpop" });
    }
    this.#signer = signer;
    this.#clock = options.clock ?? systemClock;
    let key: ZitadelPublicKey | undefined;
    try {
      key = signer.publicKey();
    } catch {
      key = undefined;
    }
    if (key !== undefined) {
      this.#key = Promise.resolve(senderKey(key));
    }
  }

  /**
   * The fingerprint of the key, which bound tokens carry as `cnf.jkt`.
   */
  async thumbprint(): Promise<string> {
    return ZitadelThumbprint.of(await this.#load());
  }

  /**
   * The signature algorithm of the proofs.
   */
  async algorithm(): Promise<string> {
    return (await this.#load()).algorithm;
  }

  /**
   * A copy of the request with a `DPoP` header, and with a token also the
   * `Authorization` header of the DPoP scheme. Token, introspection and
   * revocation requests pass no token.
   */
  async prove(
    request: Request,
    token: ZitadelAccessToken | undefined,
    nonce: string | undefined,
    options?: ZitadelCallOptions,
  ): Promise<Request> {
    const key = await this.#load();
    const claims = {
      htm: request.method,
      htu: canonicalTarget(new URL(request.url)),
      iat: Math.floor(this.#clock.now().getTime() / 1000),
      jti: base64Url(crypto.getRandomValues(new Uint8Array(16))),
      ...(nonce && { nonce }),
      ...(token !== undefined && { ath: await sha256(token.reveal()) }),
    };
    const signed = await new ZitadelJwt({ clock: this.#clock }).sign(
      claims,
      this.#signer,
      { typ: proofType, jwk: key.jwk },
      options,
    );
    const out = new Request(request);
    out.headers.set("dpop", signed);
    if (token !== undefined) {
      out.headers.set("authorization", `DPoP ${token.reveal()}`);
    }
    return out;
  }

  #load(): Promise<SenderKey> {
    this.#key ??= (async () => {
      await (this.#signer as { ready?(): Promise<void> }).ready?.();
      return senderKey(this.#signer.publicKey());
    })();
    return this.#key;
  }
}

function object(part: string): Record<string, unknown> {
  const value: unknown = JSON.parse(decoder.decode(fromBase64Url(part)));
  if (typeof value !== "object" || value === null || Array.isArray(value)) {
    throw new Error("not an object");
  }
  return value as Record<string, unknown>;
}

/**
 * The claims and the key of a proof, if it is signed with that key.
 */
async function open(
  proof: string,
  accepted: readonly string[],
): Promise<{ claims: Record<string, unknown>; key: ZitadelPublicKey }> {
  const [head, body, signature, ...rest] = proof.split(".");
  if (head === undefined || body === undefined || signature === undefined || rest.length > 0) {
    throw new Error("not a JWT");
  }
  const header = object(head);
  const jwk = publicJwk(header.jwk);
  const found = ZitadelStandardAlgorithms.find((one) => one.name === header.alg);
  if (
    header.typ !== proofType ||
    header.crit !== undefined ||
    jwk === undefined ||
    found === undefined ||
    !accepted.includes(found.name)
  ) {
    throw new Error("header");
  }
  const key = { jwk, algorithm: found.name };
  const signed = encoder.encode(`${head}.${body}`);
  if (!(await found.verify(key, signed, fromBase64Url(signature)))) {
    throw new Error("signature");
  }
  return { claims: object(body), key };
}

function jkt(claims: ZitadelClaims): string | undefined {
  const value = (claims.cnf as { readonly jkt?: unknown } | null | undefined)?.jkt;
  return typeof value === "string" && value !== "" ? value : undefined;
}

/**
 * The owner of a proof: one user and client of one issuer. A token without
 * `sub` counts against its key, so that such tokens do not share one limit.
 */
function proofOwner(claims: ZitadelClaims, thumbprint: string): string {
  const { iss, sub, client_id: client } = claims;
  const [kind, user] = typeof sub === "string" && sub !== "" ? ["sub", sub] : ["jkt", thumbprint];
  return JSON.stringify([
    kind,
    typeof iss === "string" ? iss : null,
    user,
    typeof client === "string" ? client : null,
  ]);
}

/**
 * Checks DPoP proofs (RFC 9449 4.3). A request must come with the `DPoP` scheme,
 * and its token must be bound to the key of the proof.
 *
 * @example
 * ```ts
 * const checker = new ZitadelDPoPChecker(new ZitadelReplayGuard(cache));
 * const orders = auth.resource(url, { proofs: [checker] });
 * ```
 */
export class ZitadelDPoPChecker implements ZitadelProofChecker {
  readonly bindsKey: boolean = true;
  /**
   * The accepted algorithms of proofs.
   */
  readonly algorithms: readonly string[];
  /**
   * Tokens that are bound to no key pass with `Bearer`.
   */
  readonly allowBearer: boolean;
  /**
   * The most unexpired proofs that one user and client can hold.
   */
  readonly maxProofsPerUser: number;
  readonly #replay: ZitadelReplayGuard;
  readonly #clock: ZitadelClock;
  readonly #window: number;
  readonly #nonce: ZitadelSealer | undefined;

  /**
   * @param replay refuses a proof that was used before. Several servers must
   * share its cache.
   * @param options.algorithms default RS256, PS256, ES256, ES384 and EdDSA.
   * @param options.windowSeconds how far `iat` can be from now. The default,
   * and the most, is five minutes.
   * @param options.nonce needs a nonce of this server in each proof. The sealer
   * makes it, so servers need no shared state for it.
   * @param options.allowBearer also accepts tokens that are bound to no key,
   * sent with `Bearer`. A bound token is never accepted with `Bearer`.
   * @param options.maxProofsPerUser the most unexpired proofs that one user and
   * client can hold, by the `iss`, `sub` and `client_id` of the token. A token without
   * `sub` counts against its key. The default is 5000.
   * @throws ZitadelAuthError `config_invalid`
   */
  constructor(
    replay: ZitadelReplayGuard,
    options: {
      readonly algorithms?: readonly string[] | undefined;
      readonly windowSeconds?: number | undefined;
      readonly nonce?: ZitadelSealer | undefined;
      readonly allowBearer?: boolean | undefined;
      readonly clock?: ZitadelClock | undefined;
      readonly maxProofsPerUser?: number | undefined;
    } = {},
  ) {
    const fail = (field: string) => new ZitadelAuthError("config_invalid", { field });
    if (typeof replay?.first !== "function") {
      throw fail("replayGuard");
    }
    const window = options.windowSeconds ?? maxWindowSeconds;
    if (!(window > 0 && window <= maxWindowSeconds)) {
      throw fail("window");
    }
    const { nonce } = options;
    if (nonce !== undefined && typeof nonce.seal !== "function") {
      throw fail("nonce");
    }
    const algorithms = [...(options.algorithms ?? defaultAlgorithms)];
    const known = ZitadelStandardAlgorithms.map((one) => one.name);
    if (algorithms.length === 0 || !algorithms.every((name) => known.includes(name))) {
      throw fail("algorithms");
    }
    const limit = options.maxProofsPerUser ?? defaultProofsPerUser;
    if (!(Number.isSafeInteger(limit) && limit >= 1)) {
      throw fail("maxProofsPerUser");
    }
    this.maxProofsPerUser = limit;
    this.#replay = replay;
    this.#window = window;
    this.#nonce = nonce;
    this.#clock = options.clock ?? systemClock;
    this.algorithms = Object.freeze(algorithms);
    this.allowBearer = options.allowBearer ?? false;
  }

  /**
   * The URL of the request must be the public address of the resource, and the
   * claims those of the checked token.
   *
   * @returns a `DPoP-Nonce` header when the client needs a new nonce. A refusal
   * carries it as `headers`.
   * @throws ZitadelAuthError `proof_invalid`, `proof_repeated`,
   * `proof_limit_reached` or `store_unavailable`.
   */
  async check(
    request: Request,
    claims: ZitadelClaims,
    options?: ZitadelCallOptions,
  ): Promise<Headers> {
    // Headers of the same name are joined with a comma, which no proof and no
    // token holds.
    const proof = request.headers.get("dpop");
    const authorization = request.headers.get("authorization");
    if (
      proof === null ||
      proof.length > maxProof ||
      proof.includes(",") ||
      authorization === null ||
      authorization.includes(",")
    ) {
      throw refused("invalid_dpop_proof");
    }
    const space = authorization.indexOf(" ");
    const token = space < 0 ? "" : authorization.slice(space + 1).trim();
    if (authorization.slice(0, space).toLowerCase() !== "dpop" || token === "") {
      throw refused("invalid_token");
    }

    // The key that the proof carries, and the signature made with it.
    let opened: Awaited<ReturnType<typeof open>>;
    try {
      opened = await open(proof, this.algorithms);
    } catch {
      throw refused("invalid_dpop_proof");
    }
    const { htm, htu, iat, jti, ath, nonce } = opened.claims;

    // The request that it was made for.
    const target = typeof htu === "string" ? URL.parse(htu) : null;
    if (
      htm !== request.method ||
      target === null ||
      target.username !== "" ||
      target.password !== "" ||
      canonicalTarget(target) !== canonicalTarget(new URL(request.url))
    ) {
      throw refused("invalid_dpop_proof");
    }

    // Its time and its ID.
    const now = this.#clock.now().getTime() / 1000;
    if (
      typeof iat !== "number" ||
      !(Math.abs(now - iat) <= this.#window) ||
      typeof jti !== "string" ||
      jti === "" ||
      ath !== (await sha256(token))
    ) {
      throw refused("invalid_dpop_proof");
    }

    // The binding of the token.
    const thumbprint = await ZitadelThumbprint.of(opened.key);
    if (jkt(claims) !== thumbprint) {
      throw refused("invalid_token");
    }

    const headers = await this.#checkNonce(nonce, now);

    // Last, so that only a proof that holds is used up. The entry must outlive
    // the last moment at which the proof is fresh.
    const first = await this.#replay.first(
      "dpop",
      `${thumbprint}.${jti}`,
      Math.ceil(iat - now + this.#window + 1),
      {
        ...options,
        quota: { owner: proofOwner(claims, thumbprint), limit: this.maxProofsPerUser },
      },
    );
    if (!first) {
      throw refused("invalid_dpop_proof", "proof_repeated");
    }
    return headers;
  }

  /**
   * The header with a new nonce, when the client needs one.
   */
  async #checkNonce(nonce: unknown, now: number): Promise<Headers> {
    const headers = new Headers();
    if (this.#nonce === undefined) {
      return headers;
    }
    const plain =
      typeof nonce === "string" ? await this.#nonce.open(noncePurpose, nonce) : undefined;
    const age = plain !== undefined && /^\d+$/.test(plain) ? now - Number(plain) : undefined;
    const valid = age !== undefined && Math.abs(age) <= this.#window;
    if (valid && age <= this.#window / 2) {
      return headers;
    }
    headers.set("dpop-nonce", await this.#nonce.seal(noncePurpose, String(Math.floor(now))));
    if (!valid) {
      throw refused("use_dpop_nonce", "proof_invalid", headers);
    }
    return headers;
  }
}

/**
 * The access token of a request and the scheme that it came with. An empty
 * scheme means no token.
 */
export interface SentToken {
  readonly scheme: "" | "Bearer" | "DPoP";
  readonly token?: string;
  /**
   * Two tokens, or one in the query.
   */
  readonly invalid?: true;
}

function schemeOf(value: string): SentToken["scheme"] {
  const name = (value.trim().split(" ", 1)[0] as string).toLowerCase();
  return name === "bearer" ? "Bearer" : name === "dpop" ? "DPoP" : "";
}

/**
 * Whether the `Authorization` header names the Bearer or DPoP scheme, also when
 * the token is empty or malformed. Such a request is decided by its token alone.
 *
 * @internal
 */
export function carriesToken(request: Request): boolean {
  const header = request.headers.get("authorization");
  return (
    header !== null &&
    header.split(",").some((one) => schemeOf(one.trim().split(/\s+/, 1)[0] as string) !== "")
  );
}

export function readToken(request: Request): SentToken {
  if (new URL(request.url).searchParams.has("access_token")) {
    return { scheme: "Bearer", invalid: true };
  }
  const header = request.headers.get("authorization");
  if (header === null) {
    return { scheme: "" };
  }
  const scheme = schemeOf(header);
  if (scheme === "") {
    // A second header is joined to the first one.
    const second = header
      .split(",")
      .slice(1)
      .some((one) => schemeOf(one) !== "");
    return second ? { scheme: "Bearer", invalid: true } : { scheme };
  }
  const space = header.indexOf(" ");
  const token = space < 0 ? "" : header.slice(space + 1).trim();
  return token === "" || token.includes(" ") || token.includes(",")
    ? { scheme, invalid: true }
    : { scheme, token };
}

/**
 * The first DPoP checker.
 */
export function schemeChecker(
  checkers: readonly ZitadelProofChecker[],
): ZitadelDPoPChecker | undefined {
  return checkers.find(isScheme);
}

function isScheme(checker: ZitadelProofChecker): checker is ZitadelDPoPChecker {
  return checker.bindsKey === true && "allowBearer" in checker && "algorithms" in checker;
}

/**
 * Whether a token can come with `Bearer` at all.
 */
export function allowsBearer(checkers: readonly ZitadelProofChecker[]): boolean {
  return !checkers.some((one) => isScheme(one) && !one.allowBearer);
}

/**
 * The request as sent to the public address of the API, so that no checker
 * reads it from the `Host` header. The body of the request stays readable.
 */
export function publicRequest(
  request: Request,
  address: string | undefined,
  withBody: boolean,
): Request {
  const { pathname, search, origin } = new URL(request.url);
  const target = `${address === undefined ? origin : new URL(address).origin}${pathname}${search}`;
  const init: RequestInit & { duplex?: "half" } = {
    method: request.method,
    headers: request.headers,
    signal: request.signal,
  };
  if (withBody && request.body !== null && !request.bodyUsed) {
    init.body = request.clone().body;
    init.duplex = "half";
  }
  const out = new Request(target, init);
  if (withBody && request.bodyUsed) {
    // A checker of the body then refuses, because it cannot read it.
    Object.defineProperty(out, "bodyUsed", { value: true });
  }
  return out;
}

/**
 * Why a token was not accepted. 503 means that the check could not be done, and
 * 429 that the caller holds too many unexpired proofs.
 */
export interface Refusal {
  readonly status: 401 | 429 | 503;
  /**
   * The error of the challenge.
   */
  readonly name: string;
  readonly code: ZitadelErrorCode;
  readonly cause?: unknown;
}

/**
 * The HTTP status of a refused proof.
 */
function refusalStatus(code: ZitadelErrorCode): Refusal["status"] {
  if (code === "proof_limit_reached") {
    return 429;
  }
  return code === "store_unavailable" || code === "server_unavailable" ? 503 : 401;
}

/**
 * Checks the proofs of a verified token that came with the scheme. The headers
 * go on the answer, also after a refusal.
 *
 * @param address the public address of the API.
 */
export async function checkBinding(
  request: Request,
  address: string | undefined,
  scheme: string,
  claims: ZitadelClaims,
  checkers: readonly ZitadelProofChecker[],
): Promise<{ readonly headers: Headers; readonly refusal?: Refusal }> {
  const headers = new Headers();
  const refusal: Refusal = { status: 401, name: "invalid_token", code: "proof_invalid" };
  const hasScheme = schemeChecker(checkers) !== undefined;
  if (
    scheme === "DPoP"
      ? !hasScheme || jkt(claims) === undefined
      : // A token that is bound to a key is worthless without a check of that key.
        (claims.cnf !== undefined &&
          (hasScheme || !checkers.some((one) => one.bindsKey === true))) ||
        (hasScheme && !allowsBearer(checkers))
  ) {
    return { headers, refusal };
  }
  const collect = (added: Headers | undefined) =>
    added?.forEach((value, name) => void headers.append(name, value));
  for (const checker of checkers) {
    const dpop = isScheme(checker);
    if (dpop && scheme !== "DPoP") {
      continue;
    }
    try {
      collect(
        await checker.check(publicRequest(request, address, !dpop), claims, {
          signal: request.signal,
        }),
      );
    } catch (cause) {
      request.signal.throwIfAborted();
      collect((cause as { readonly headers?: Headers } | undefined)?.headers);
      const known = ZitadelAuthError.is(cause) ? cause : undefined;
      const code = known?.code ?? "proof_invalid";
      return {
        headers,
        refusal: {
          status: refusalStatus(code),
          name: (scheme === "DPoP" && known?.serverError) || "invalid_token",
          code,
          cause,
        },
      };
    }
  }
  return { headers };
}

/**
 * The challenges of an API with these checkers. The one of the scheme that was
 * used comes first and carries the error. An API that needs DPoP has no
 * `Bearer` challenge.
 */
export function bindingChallenges(
  fields: ZitadelChallengeFields,
  scheme: string,
  checkers: readonly ZitadelProofChecker[],
): ZitadelChallenge[] {
  const found = schemeChecker(checkers);
  if (found === undefined) {
    return [new ZitadelChallenge({ ...fields, scheme: "Bearer" })];
  }
  const clean = { ...fields, error: undefined, errorDescription: undefined };
  const dpop = (of: ZitadelChallengeFields) =>
    new ZitadelChallenge({ ...of, scheme: "DPoP", algs: found.algorithms });
  if (!allowsBearer(checkers)) {
    return [dpop(fields)];
  }
  return scheme === "DPoP"
    ? [dpop(fields), new ZitadelChallenge({ ...clean, scheme: "Bearer" })]
    : [new ZitadelChallenge({ ...fields, scheme: "Bearer" }), dpop(clean)];
}
