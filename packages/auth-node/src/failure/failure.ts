/**
 * The closed list of error codes. It is equal in all Zitadel auth libraries.
 *
 * @example
 * ```ts
 * if (error.code === ZitadelErrorCode.ServerUnavailable) { retryLater(); }
 * ```
 */
export const ZitadelErrorCode: {
  readonly AssuranceRequired: "assurance_required";
  readonly CallbackInvalid: "callback_invalid";
  readonly ConfigInvalid: "config_invalid";
  readonly CredentialFailed: "credential_failed";
  readonly IssuerMismatch: "issuer_mismatch";
  readonly IssuerNotAllowed: "issuer_not_allowed";
  readonly LoginRefused: "login_refused";
  readonly LoginRequired: "login_required";
  readonly PermissionMissing: "permission_missing";
  readonly ProofInvalid: "proof_invalid";
  readonly ProofLimitReached: "proof_limit_reached";
  readonly ProofRepeated: "proof_repeated";
  readonly RenewalRefused: "renewal_refused";
  readonly ServerRefused: "server_refused";
  readonly ServerUnavailable: "server_unavailable";
  readonly SessionTooLarge: "session_too_large";
  readonly StoreUnavailable: "store_unavailable";
  readonly TokenExpired: "token_expired";
  readonly TokenInvalid: "token_invalid";
  readonly TryAgain: "try_again";
  readonly WebhookInvalid: "webhook_invalid";
} = Object.freeze({
  AssuranceRequired: "assurance_required",
  CallbackInvalid: "callback_invalid",
  ConfigInvalid: "config_invalid",
  CredentialFailed: "credential_failed",
  IssuerMismatch: "issuer_mismatch",
  IssuerNotAllowed: "issuer_not_allowed",
  LoginRefused: "login_refused",
  LoginRequired: "login_required",
  PermissionMissing: "permission_missing",
  ProofInvalid: "proof_invalid",
  ProofLimitReached: "proof_limit_reached",
  ProofRepeated: "proof_repeated",
  RenewalRefused: "renewal_refused",
  ServerRefused: "server_refused",
  ServerUnavailable: "server_unavailable",
  SessionTooLarge: "session_too_large",
  StoreUnavailable: "store_unavailable",
  TokenExpired: "token_expired",
  TokenInvalid: "token_invalid",
  TryAgain: "try_again",
  WebhookInvalid: "webhook_invalid",
});

/**
 * One code of {@link ZitadelErrorCode}.
 */
export type ZitadelErrorCode = (typeof ZitadelErrorCode)[keyof typeof ZitadelErrorCode];

const brand: unique symbol = Symbol.for("zitadel.auth.error") as never;

/**
 * The extra fields that belong to one code. A code without fields has none.
 */
export type ZitadelErrorDetails<C extends ZitadelErrorCode> = C extends "config_invalid"
  ? { readonly field: string }
  : C extends "login_required"
    ? { readonly loginUrl: URL | undefined }
    : Readonly<Record<string, never>>;

/**
 * Optional facts about a failure. None of them ever appears in the message.
 */
export interface ZitadelErrorInfo {
  readonly cause?: unknown;
  readonly standard?: string | undefined;
  readonly serverError?: string | undefined;
  readonly serverDescription?: string | undefined;
  readonly consentUrl?: string | undefined;
  readonly consentCause?: string | undefined;
}

const statuses: Partial<Record<ZitadelErrorCode, 400 | 401 | 403 | 429 | 502 | 503>> = {
  assurance_required: 401,
  callback_invalid: 400,
  credential_failed: 503,
  issuer_mismatch: 400,
  login_refused: 403,
  login_required: 401,
  permission_missing: 403,
  proof_invalid: 401,
  proof_limit_reached: 429,
  proof_repeated: 401,
  server_refused: 502,
  server_unavailable: 503,
  store_unavailable: 503,
  token_expired: 401,
  token_invalid: 401,
  try_again: 503,
  webhook_invalid: 401,
};

const temporaryCodes: ReadonlySet<ZitadelErrorCode> = new Set<ZitadelErrorCode>([
  ZitadelErrorCode.CredentialFailed,
  ZitadelErrorCode.ProofLimitReached,
  ZitadelErrorCode.ServerUnavailable,
  ZitadelErrorCode.StoreUnavailable,
  ZitadelErrorCode.TryAgain,
]);

/**
 * Every failure of the library. Check it with {@link ZitadelAuthError.is}, which
 * also works when two copies of the package are installed.
 *
 * The message holds only the code, so it never leaks a token, a secret or the
 * `error_description` of the server.
 *
 * @example
 * ```ts
 * throw new ZitadelAuthError("store_unavailable", {}, { cause });
 * ```
 */
export class ZitadelAuthError<C extends ZitadelErrorCode = ZitadelErrorCode> extends Error {
  readonly code: C;
  readonly details: ZitadelErrorDetails<C>;
  readonly standard: string | undefined;
  readonly serverError: string | undefined;
  readonly serverDescription: string | undefined;
  /**
   * The page where the user gives consent, from a `consent_required` answer.
   */
  readonly consentUrl: string | undefined;
  /**
   * The reason of a `consent_required` answer, as the server wrote it.
   */
  readonly consentCause: string | undefined;
  /**
   * True means that the same call can work later.
   */
  readonly temporary: boolean;
  /**
   * The HTTP status of an answer for this failure.
   */
  get httpStatus(): 400 | 401 | 403 | 429 | 500 | 502 | 503 {
    return statuses[this.code] ?? 500;
  }

  constructor(code: C, details: ZitadelErrorDetails<C>, info: ZitadelErrorInfo = {}) {
    const field = "field" in details ? ` (${String(details.field)})` : "";
    super(`${code}${field}`, info.cause === undefined ? undefined : { cause: info.cause });
    this.name = "ZitadelAuthError";
    this.code = code;
    this.details = Object.freeze({ ...details }) as ZitadelErrorDetails<C>;
    this.standard = info.standard;
    this.serverError = info.serverError;
    this.serverDescription = info.serverDescription;
    this.consentUrl = info.consentUrl;
    this.consentCause = info.consentCause;
    this.temporary = temporaryCodes.has(code);
    Object.defineProperty(this, brand, { value: true });
  }

  /**
   * True if the value is an error of this library, and has the given code if
   * one is passed.
   */
  static is<K extends ZitadelErrorCode = ZitadelErrorCode>(
    value: unknown,
    code?: K,
  ): value is ZitadelAuthError<K> {
    if (typeof value !== "object" || value === null || !(brand in value)) {
      return false;
    }
    return code === undefined || (value as unknown as ZitadelAuthError).code === code;
  }

  static override [Symbol.hasInstance](value: unknown): boolean {
    return typeof value === "object" && value !== null && brand in value;
  }
}

// Every part after the name is optional, so a match never fails and never starts
// again inside the same text: a hostile header costs one pass.
const parameter = /([A-Za-z0-9_.-]+)(?:\s*(=)\s*(?:"([^"\\]*(?:\\.[^"\\]*)*)("?)|([^\s,"]*)))?/g;
const words = (value: string): readonly string[] => value.split(/\s+/).filter(Boolean);

/**
 * The fields of a {@link ZitadelChallenge}.
 */
export interface ZitadelChallengeFields {
  /**
   * Default `Bearer`.
   */
  readonly scheme?: string | undefined;
  readonly realm?: string | undefined;
  readonly error?: string | undefined;
  readonly errorDescription?: string | undefined;
  readonly scope?: readonly string[] | undefined;
  readonly acrValues?: readonly string[] | undefined;
  readonly maxAgeSeconds?: number | undefined;
  readonly resourceMetadata?: string | undefined;
  /**
   * The accepted algorithms of DPoP proofs, RFC 9449.
   */
  readonly algs?: readonly string[] | undefined;
}

/**
 * A `WWW-Authenticate` challenge, RFC 6750 and RFC 9470.
 *
 * @example
 * ```ts
 * new ZitadelChallenge({ error: "insufficient_scope", scope: ["orders"] }).toString();
 * ```
 */
export class ZitadelChallenge {
  readonly scheme: string;
  readonly realm: string | undefined;
  readonly error: string | undefined;
  readonly errorDescription: string | undefined;
  readonly scope: readonly string[] | undefined;
  readonly acrValues: readonly string[] | undefined;
  readonly maxAgeSeconds: number | undefined;
  readonly resourceMetadata: string | undefined;
  readonly algs: readonly string[] | undefined;

  constructor(fields: ZitadelChallengeFields = {}) {
    this.scheme = fields.scheme ?? "Bearer";
    this.realm = fields.realm;
    this.error = fields.error;
    this.errorDescription = fields.errorDescription;
    this.scope = fields.scope;
    this.acrValues = fields.acrValues;
    this.maxAgeSeconds = fields.maxAgeSeconds;
    this.resourceMetadata = fields.resourceMetadata;
    this.algs = fields.algs;
    Object.freeze(this);
  }

  /**
   * The first Bearer or DPoP challenge of the header values, or `undefined`.
   */
  static parse(headers: string | readonly string[]): ZitadelChallenge | undefined {
    for (const header of [headers].flat()) {
      const [, scheme = "", rest = ""] = /^\s*(\S+)\s*(.*)$/s.exec(header) ?? [];
      if (!/^(bearer|dpop)$/i.test(scheme)) {
        continue;
      }
      const found = new Map<string, string>();
      for (const match of rest.matchAll(parameter)) {
        const [, name = "", equals, quoted, closing, plain = ""] = match;
        if (equals === undefined) {
          continue;
        }
        // A quoted value that never ends is no value.
        const value = closing === '"' ? (quoted as string).replace(/\\(.)/g, "$1") : plain;
        found.set(name.toLowerCase(), value);
      }
      const list = (name: string) => {
        const value = found.get(name);
        return value === undefined ? undefined : words(value);
      };
      const age = found.get("max_age");
      return new ZitadelChallenge({
        scheme,
        realm: found.get("realm"),
        error: found.get("error"),
        errorDescription: found.get("error_description"),
        scope: list("scope"),
        acrValues: list("acr_values"),
        maxAgeSeconds: age !== undefined && /^\d+$/.test(age) ? Number(age) : undefined,
        resourceMetadata: found.get("resource_metadata"),
        algs: list("algs"),
      });
    }
    return undefined;
  }

  toString(): string {
    const list = [
      ["realm", this.realm],
      ["error", this.error],
      ["error_description", this.errorDescription],
      ["scope", this.scope?.join(" ")],
      ["acr_values", this.acrValues?.join(" ")],
      ["max_age", this.maxAgeSeconds?.toString()],
      ["resource_metadata", this.resourceMetadata],
      ["algs", this.algs?.join(" ")],
    ]
      .filter((pair): pair is [string, string] => Boolean(pair[1]))
      // A line break would end the header.
      .map(
        // RFC 9470 writes `max_age` without quotes.
        ([name, value]) =>
          name === "max_age"
            ? `${name}=${value}`
            : `${name}="${value.replace(/[\r\n\0]/g, "").replace(/["\\]/g, "\\$&")}"`,
      )
      .join(", ");
    return list === "" ? this.scheme : `${this.scheme} ${list}`;
  }
}

/**
 * The fields of a problem body.
 */
export interface ZitadelProblemFields {
  readonly type?: URL | string | undefined;
  readonly title: string;
  readonly status: number;
  readonly detail?: string | undefined;
  readonly instance?: URL | string | undefined;
  /**
   * More members of the body. They cannot replace the members above.
   */
  readonly extensions?: Readonly<Record<string, unknown>> | undefined;
}

/**
 * The error body of RFC 9457.
 *
 * @throws ZitadelAuthError `config_invalid` if `status` is outside 400 to 599.
 * @example
 * ```ts
 * return new ZitadelProblem({ title: "The order is closed", status: 409 }).toResponse();
 * ```
 */
export class ZitadelProblem {
  /**
   * Left out of the body when unset, which RFC 9457 reads as `about:blank`.
   */
  readonly type: string | undefined;
  readonly title: string;
  readonly status: number;
  readonly detail: string | undefined;
  readonly instance: string | undefined;
  readonly extensions: Readonly<Record<string, unknown>> | undefined;

  constructor(fields: ZitadelProblemFields) {
    if (!Number.isInteger(fields.status) || fields.status < 400 || fields.status > 599) {
      throw new ZitadelAuthError("config_invalid", { field: "status" });
    }
    this.type = fields.type === undefined ? undefined : String(fields.type) || undefined;
    this.title = fields.title;
    this.status = fields.status;
    this.detail = fields.detail;
    this.instance = fields.instance === undefined ? undefined : String(fields.instance);
    this.extensions = fields.extensions;
    Object.freeze(this);
  }

  /**
   * The body, with the extensions as members of their own.
   */
  toJSON(): Readonly<Record<string, unknown>> {
    const { extensions, ...members } = this;
    return { ...extensions, ...members };
  }

  /**
   * A response with the content type `application/problem+json`.
   */
  toResponse(headers?: HeadersInit): Response {
    const result = new Headers(headers);
    result.set("content-type", "application/problem+json");
    return new Response(JSON.stringify(this), { status: this.status, headers: result });
  }
}
