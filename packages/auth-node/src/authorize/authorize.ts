import { ZitadelAuthError } from "../failure/failure.ts";
import type { ZitadelResourceUrl } from "../identifier/identifier.ts";
import { base64Url } from "../jose/jose.ts";
import type { ZitadelCallOptions, ZitadelServices } from "../port/port.ts";

/**
 * The request to the login page. A step returns a changed copy.
 */
export interface ZitadelAuthorizeRequest {
  readonly params: URLSearchParams;
  readonly state?: string | undefined;
  readonly nonce?: string | undefined;
  /**
   * The PKCE verifier. It never goes to the login page.
   */
  readonly verifier?: string | undefined;
}

/**
 * The answer in the callback, next to what the attempt expects.
 */
export interface ZitadelAuthorizeAnswer {
  readonly params: URLSearchParams;
  readonly state: string;
  readonly nonce: string;
  readonly verifier: string;
  readonly issuer: string;
  /**
   * The server announces that every answer names it, RFC 9207.
   */
  readonly issuerRequired: boolean;
}

/**
 * Changes the login request or checks the answer.
 */
export interface ZitadelAuthorizeStep {
  prepare(
    request: ZitadelAuthorizeRequest,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelAuthorizeRequest>;

  accept(
    answer: ZitadelAuthorizeAnswer,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelAuthorizeAnswer>;
}

/**
 * A fresh value of 256 random bits.
 *
 * @example
 * ```ts
 * const state = randomValue(globalThis.crypto);
 * ```
 */
export function randomValue(random: ZitadelServices["random"]): string {
  return base64Url(random.getRandomValues(new Uint8Array(32)));
}

function changed(
  request: ZitadelAuthorizeRequest,
  values: Readonly<Record<string, string>>,
): URLSearchParams {
  const params = new URLSearchParams(request.params);
  for (const [name, value] of Object.entries(values)) {
    params.set(name, value);
  }
  return params;
}

/**
 * The state ties the answer to the attempt, and the nonce ties the ID token to it.
 *
 * @example
 * ```ts
 * const step = new ZitadelStateStep();
 * ```
 */
export class ZitadelStateStep implements ZitadelAuthorizeStep {
  readonly #random: ZitadelServices["random"];

  constructor(random: ZitadelServices["random"] = globalThis.crypto) {
    this.#random = random;
  }

  async prepare(request: ZitadelAuthorizeRequest): Promise<ZitadelAuthorizeRequest> {
    const state = randomValue(this.#random);
    const nonce = randomValue(this.#random);
    return { ...request, state, nonce, params: changed(request, { state, nonce }) };
  }

  async accept(answer: ZitadelAuthorizeAnswer): Promise<ZitadelAuthorizeAnswer> {
    if (answer.state === "" || answer.params.getAll("state").join() !== answer.state) {
      throw new ZitadelAuthError("callback_invalid", {});
    }
    return answer;
  }
}

/**
 * Proof Key for Code Exchange with S256, RFC 7636.
 *
 * @example
 * ```ts
 * const step = new ZitadelPkceStep();
 * ```
 */
export class ZitadelPkceStep implements ZitadelAuthorizeStep {
  readonly #random: ZitadelServices["random"];

  constructor(random: ZitadelServices["random"] = globalThis.crypto) {
    this.#random = random;
  }

  async prepare(request: ZitadelAuthorizeRequest): Promise<ZitadelAuthorizeRequest> {
    const verifier = randomValue(this.#random);
    const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(verifier));
    return {
      ...request,
      verifier,
      params: changed(request, {
        code_challenge: base64Url(new Uint8Array(digest)),
        code_challenge_method: "S256",
      }),
    };
  }

  accept(answer: ZitadelAuthorizeAnswer): Promise<ZitadelAuthorizeAnswer> {
    return answer.verifier === ""
      ? Promise.reject(new ZitadelAuthError("callback_invalid", {}))
      : Promise.resolve(answer);
  }
}

/**
 * Checks which server answered, RFC 9207.
 *
 * @example
 * ```ts
 * const step = new ZitadelIssuerStep();
 * ```
 */
export class ZitadelIssuerStep implements ZitadelAuthorizeStep {
  async prepare(request: ZitadelAuthorizeRequest): Promise<ZitadelAuthorizeRequest> {
    return request;
  }

  async accept(answer: ZitadelAuthorizeAnswer): Promise<ZitadelAuthorizeAnswer> {
    const found = answer.params.get("iss");
    if (found === null ? answer.issuerRequired : found !== answer.issuer) {
      throw new ZitadelAuthError("issuer_mismatch", {});
    }
    return answer;
  }
}

/**
 * Names the APIs that the tokens are for, RFC 8707.
 *
 * @example
 * ```ts
 * const step = new ZitadelResourceStep([resource]);
 * ```
 */
export class ZitadelResourceStep implements ZitadelAuthorizeStep {
  readonly #resources: readonly ZitadelResourceUrl[];

  constructor(resources: readonly ZitadelResourceUrl[]) {
    this.#resources = resources;
  }

  async prepare(request: ZitadelAuthorizeRequest): Promise<ZitadelAuthorizeRequest> {
    const params = new URLSearchParams(request.params);
    for (const resource of this.#resources) {
      params.append("resource", resource);
    }
    return { ...request, params };
  }

  async accept(answer: ZitadelAuthorizeAnswer): Promise<ZitadelAuthorizeAnswer> {
    return answer;
  }
}

/**
 * How strong and how recent a login must be.
 */
export interface ZitadelAssurance {
  /**
   * The login used a second factor.
   */
  readonly mfa?: boolean | undefined;
  /**
   * The login is at most this old. Greater than 0.
   */
  readonly maxAgeSeconds?: number | undefined;
  /**
   * The `acr` claim is one of these.
   */
  readonly acr?: readonly string[] | undefined;
}

/**
 * The JSON form of an assurance, which all libraries share.
 */
export interface ZitadelWireAssurance {
  readonly mfa?: boolean | undefined;
  /**
   * Whole seconds.
   */
  readonly maxAgeSeconds?: number | undefined;
  readonly acrValues?: readonly string[] | undefined;
}

/**
 * The shared form of an assurance. Empty values are left out.
 *
 * @example
 * ```ts
 * const wire = toWireAssurance({ mfa: true });
 * ```
 */
export function toWireAssurance(assurance: ZitadelAssurance = {}): ZitadelWireAssurance {
  const { mfa, maxAgeSeconds, acr } = assurance;
  return {
    ...(mfa && { mfa: true }),
    // The other libraries read a whole number.
    ...(maxAgeSeconds && { maxAgeSeconds: Math.round(maxAgeSeconds) }),
    ...(acr?.length && { acrValues: acr }),
  };
}

/**
 * The assurance of the shared form, or `undefined` if it asks for nothing.
 *
 * @example
 * ```ts
 * const assurance = fromWireAssurance({ mfa: true });
 * ```
 */
export function fromWireAssurance(
  wire: ZitadelWireAssurance | undefined,
): ZitadelAssurance | undefined {
  const { mfa, maxAgeSeconds, acrValues } = wire ?? {};
  if (!mfa && !maxAgeSeconds && !acrValues?.length) {
    return undefined;
  }
  return {
    ...(mfa && { mfa: true }),
    ...(maxAgeSeconds && { maxAgeSeconds }),
    ...(acrValues?.length && { acr: acrValues }),
  };
}

/**
 * @throws ZitadelAuthError `config_invalid` if `maxAgeSeconds` is not a positive whole number.
 *
 * @example
 * ```ts
 * checkAssurance({ mfa: true });
 * ```
 */
export function checkAssurance(assurance: ZitadelAssurance): void {
  const { maxAgeSeconds } = assurance;
  if (maxAgeSeconds !== undefined && !(Number.isInteger(maxAgeSeconds) && maxAgeSeconds > 0)) {
    throw new ZitadelAuthError("config_invalid", { field: "maxAgeSeconds" });
  }
}

/**
 * True if the login is strong and recent enough.
 *
 * @example
 * ```ts
 * const enough = meetsAssurance({ mfa: true }, principal, { now: new Date(), leewaySeconds: 60, mfaAcrValues: [] });
 * ```
 */
export function meetsAssurance(
  assurance: ZitadelAssurance,
  login: {
    readonly acr?: string | undefined;
    readonly amr?: readonly string[] | undefined;
    readonly authTime?: Date | undefined;
  },
  rules: {
    readonly now: Date;
    readonly leewaySeconds: number;
    readonly mfaAcrValues: readonly string[];
  },
): boolean {
  const { acr, amr = [], authTime } = login;
  if (
    assurance.mfa &&
    !amr.includes("mfa") &&
    (acr === undefined || !rules.mfaAcrValues.includes(acr))
  ) {
    return false;
  }
  if (assurance.acr?.length && (acr === undefined || !assurance.acr.includes(acr))) {
    return false;
  }
  if (assurance.maxAgeSeconds === undefined) {
    return true;
  }
  return (
    authTime !== undefined &&
    rules.now.getTime() - authTime.getTime() <=
      (assurance.maxAgeSeconds + rules.leewaySeconds) * 1000
  );
}

/**
 * Asks the login page for a recent or strong login, `max_age` and `acr_values`.
 *
 * @example
 * ```ts
 * const step = new ZitadelAssuranceStep({ mfa: true });
 * ```
 */
export class ZitadelAssuranceStep implements ZitadelAuthorizeStep {
  readonly #assurance: ZitadelAssurance;
  readonly #mfaAcrValues: readonly string[];

  constructor(assurance: ZitadelAssurance, mfaAcrValues: readonly string[] = ["mfa"]) {
    checkAssurance(assurance);
    this.#assurance = assurance;
    this.#mfaAcrValues = mfaAcrValues;
  }

  async prepare(request: ZitadelAuthorizeRequest): Promise<ZitadelAuthorizeRequest> {
    const { maxAgeSeconds, acr, mfa } = this.#assurance;
    const values = acr?.length ? acr : mfa ? this.#mfaAcrValues : [];
    return {
      ...request,
      params: changed(request, {
        ...(maxAgeSeconds !== undefined && { max_age: String(maxAgeSeconds) }),
        ...(values.length > 0 && { acr_values: values.join(" ") }),
      }),
    };
  }

  async accept(answer: ZitadelAuthorizeAnswer): Promise<ZitadelAuthorizeAnswer> {
    return answer;
  }
}
