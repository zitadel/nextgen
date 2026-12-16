import { apiErrorCode } from "@zitadel/api/runtime/fetch";
import { ProjOriginNotAllowedError } from "@zitadel/api/generated/errors";

import { type ZitadelErrorCode, ZitadelLibError } from "@/lib/lib-error";

import { describeRejection } from "./rejection";

/**
 * Why a backend refused something it decided itself, as the CLI words it. Each
 * reason has one wording in `src/cli/core/advice.ts`.
 */
export type BackendReason =
  | "backend-flow-unnamed"
  | "backend-method-not-offered"
  | "backend-operation-method"
  | "backend-operation-similar"
  | "backend-operation-unknown"
  | "backend-path-unknown"
  | "backend-user-lookup-forbidden"
  | "backend-user-unreadable"
  | "backend-preview-unset"
  | "backend-release-revoked"
  | "backend-schema-unnamed"
  | "backend-team-unnamed"
  | "backend-user-ambiguous"
  | "backend-user-too-long"
  | "backend-user-unnamed"
  | "backend-variable-unset";

/**
 * What a failure is, for a failure the backend did not refuse of its own
 * accord, as the CLI words it. Each reason has one wording in
 * `src/cli/core/advice.ts`.
 */
export type BackendKind =
  | "backend-unreachable"
  | "backend-unreadable"
  | "backend-timeout"
  | "backend-endpoint-missing"
  | "backend-rejected"
  | "backend-failed";

/** What a failure carries beyond its message. */
export type BackendErrorOptions = Readonly<{
  /** The HTTP status, when the failure is an answer from the server. */
  status?: number | undefined;
  /** The URL that was requested, when the failure is an answer from the server. */
  url?: string | undefined;
  /** The parsed body the server answered with. */
  body?: unknown;
  /** The server's ID for the request, which finds it in the server's logs. */
  requestId?: string | undefined;
  /** Why the backend refused, when it refused of its own accord. */
  refused?: BackendReason | undefined;
  /** Structured facts about the failure. */
  details?: unknown;
  /** The failure this one was made from. */
  cause?: unknown;
}>;

/**
 * Anything the backend fails with. A caller catches this, or one of its
 * subclasses, and never the transport's own error type.
 *
 * @remarks
 * Raised for two kinds of failure alike: an answer the server refused with
 * (it carries the status, the URL and the body), and a request the backend
 * itself would not make (it carries a message and a reason, and no status).
 */
export class BackendError extends ZitadelLibError {
  override readonly name: string = "BackendError";
  readonly status: number | undefined;
  readonly url: string | undefined;
  readonly body: unknown;
  readonly requestId: string | undefined;
  readonly refused: BackendReason | undefined;
  private readonly facts: unknown;

  constructor(message: string, options: BackendErrorOptions = {}) {
    super(message, options.cause);
    this.status = options.status;
    this.url = options.url;
    this.body = options.body;
    this.requestId = options.requestId;
    this.refused = options.refused;
    this.facts = options.details;
  }

  /**
   * The product code the failure is reported with, from what the server
   * answered, or from the kind of failure when it did not.
   *
   * @remarks
   * A `401` or `403` is a bad or missing credential, except a `403` naming an
   * origin the project does not hold, which is a refused target that
   * re-authenticating would never fix. A `404` is something missing. A `409` is
   * the platform refusing because of the state it holds, so a conflict. A `410`
   * is gone rather than never there, which is still something missing. A `429`
   * is the server asking for less traffic, so it joins the failures worth
   * retrying, as `E_NETWORK`, with a `5xx`. Anything else in the 4xx range is a
   * body the CLI sent that was rejected.
   *
   * @returns The code.
   */
  override get code(): ZitadelErrorCode {
    if (this instanceof UnavailableError && this.why !== undefined) {
      return "E_NETWORK";
    }
    if (this.status === undefined || this.url === undefined) {
      return this.codeOfClass();
    }
    if (this.status === 404) {
      return "E_NOT_FOUND";
    }
    if (this.cause instanceof ProjOriginNotAllowedError) {
      return "E_VALIDATION";
    }
    if (this.status === 401 || this.status === 403) {
      return "E_AUTH";
    }
    if (this.status === 409) {
      return "E_CONFLICT";
    }
    if (this.status === 410) {
      return "E_NOT_FOUND";
    }
    if (this.status === 429 || this.status >= 500) {
      return "E_NETWORK";
    }

    return "E_VALIDATION";
  }

  /**
   * Which condition this is: why the backend refused of its own accord, or
   * the kind of failure an answer or its absence makes.
   *
   * @returns The reason.
   */
  override get reason(): BackendReason | BackendKind {
    if (this.refused !== undefined) {
      return this.refused;
    }
    if (this instanceof UnavailableError && this.why !== undefined) {
      return `backend-${this.why}`;
    }
    if (this.status === 404) {
      return this.serverCode === "req.not_found" ? "backend-endpoint-missing" : "backend-failed";
    }
    if (this.status !== undefined && this.url !== undefined && this.body !== undefined) {
      return "backend-rejected";
    }

    return "backend-failed";
  }

  /**
   * The facts the failure was made with, as a report shows them.
   *
   * @returns The facts, none when it was made with none or with something that is not a record.
   */
  override get details(): Readonly<Record<string, unknown>> {
    return typeof this.facts === "object" && this.facts !== null && !Array.isArray(this.facts)
      ? Object.fromEntries(Object.entries(this.facts))
      : {};
  }

  /**
   * What the server's answer says it refused, for the CLI's hint.
   *
   * @returns The description, empty when the body names nothing.
   */
  override get adviceFacts(): Readonly<Record<string, unknown>> {
    return { rejection: describeRejection(this.body) };
  }

  /**
   * The code a class of failure carries when there is no answer to read it from.
   *
   * @returns The code.
   */
  protected codeOfClass(): ZitadelErrorCode {
    return "E_VALIDATION";
  }

  /**
   * The server's stable machine-readable error code, such as `dep.conflict`.
   *
   * @remarks
   * Read by the contract's own reader rather than here: what the error envelope
   * looks like is the API package's to say, and a second answer to the same
   * question is a second thing to change the day the envelope changes.
   *
   * @returns The code, or undefined for a body that is not the platform's error
   * envelope, as from a proxy.
   */
  get serverCode(): string | undefined {
    return apiErrorCode(this.body);
  }
}

/** Something that is not there: a `404`, or a name that matches nothing. */
export class NotFoundError extends BackendError {
  override readonly name: string = "NotFoundError";

  protected override codeOfClass(): ZitadelErrorCode {
    return "E_NOT_FOUND";
  }
}

/** The state the server holds refused the request: a `409`, or content that can never be served. */
export class ConflictError extends BackendError {
  override readonly name: string = "ConflictError";

  protected override codeOfClass(): ZitadelErrorCode {
    return "E_CONFLICT";
  }
}

/** The request was wrong: a rejected body, or a value the backend would not send. */
export class InvalidError extends BackendError {
  override readonly name: string = "InvalidError";
}

/**
 * The credential was not accepted: a `401`. Nothing the caller asks for can
 * succeed until it presents one the server knows, so a caller that tolerates a
 * refusal of permission must not tolerate this.
 */
export class UnauthorizedError extends BackendError {
  override readonly name: string = "UnauthorizedError";

  protected override codeOfClass(): ZitadelErrorCode {
    return "E_AUTH";
  }
}

/**
 * The credential was accepted but may not do this: a `403`. A caller that can
 * carry on without what it asked for — a read it only wanted if allowed —
 * tolerates this one and nothing else.
 */
export class ForbiddenError extends BackendError {
  override readonly name: string = "ForbiddenError";

  protected override codeOfClass(): ZitadelErrorCode {
    return "E_AUTH";
  }
}

/** Why a request got no usable response. */
export type UnavailableReason = "unreachable" | "unreadable" | "timeout";

/** What an {@link UnavailableError} carries beyond a {@link BackendError}. */
export type UnavailableErrorOptions = BackendErrorOptions &
  Readonly<{
    /** Why no response came, when none did. */
    why?: UnavailableReason | undefined;
  }>;

/** The server could not be used: it did not answer, or it failed with a `5xx`. */
export class UnavailableError extends BackendError {
  override readonly name: string = "UnavailableError";
  readonly why: UnavailableReason | undefined;

  constructor(message: string, options: UnavailableErrorOptions = {}) {
    super(message, options);
    this.why = options.why;
  }

  protected override codeOfClass(): ZitadelErrorCode {
    return "E_NETWORK";
  }
}
