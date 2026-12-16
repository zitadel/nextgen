import { type ZitadelErrorCode, ZitadelLibError } from "@/lib/errors";

/**
 * Why a publish is refused before anything is sent, as the CLI words it. Each
 * reason has one wording in `src/cli/core/advice.ts`.
 */
export type PublishReason =
  | "publish-release-body-invalid"
  | "publish-client-secret-missing"
  | "publish-client-secret-not-secret"
  | "publish-credentials-share-variable"
  | "publish-connection-id-missing"
  | "publish-connection-id-is-secret"
  | "publish-connection-secret-missing"
  | "publish-connection-secret-not-secret"
  | "publish-validation-failed"
  | "publish-validation-failed-newer-key"
  | "publish-literal-secret"
  | "publish-literal-secret-newer-key";

/**
 * What a publish refusal carries beyond its message.
 */
export type PublishErrorOptions = {
  /**
   * The product code the failure is reported with.
   */
  readonly code: ZitadelErrorCode;

  /**
   * Why the publish is refused.
   */
  readonly reason: PublishReason;

  /**
   * Structured facts about the refusal, for a `--json` reader.
   */
  readonly details?: Record<string, unknown> | undefined;

  /**
   * Facts only the CLI's wording reads; a report does not show them.
   */
  readonly advice?: Record<string, unknown> | undefined;
};

/**
 * A publish refused before anything is sent.
 *
 * @remarks
 * It says what failed, in its message and its facts; what to do about it is the
 * CLI's, by `reason`.
 */
export class PublishError extends ZitadelLibError {
  /**
   * The class's name, which a log or a stack trace shows.
   */
  override readonly name: string = "PublishError";

  /**
   * The error code it is reported with.
   */
  override readonly code: ZitadelErrorCode;

  /**
   * Why the publish is refused.
   */
  override readonly reason: PublishReason;

  /**
   * Structured facts about the refusal, for a `--json` reader.
   */
  private readonly facts: Record<string, unknown> | undefined;

  /**
   * Facts only the CLI's wording reads.
   */
  private readonly forAdvice: Record<string, unknown> | undefined;

  /**
   * Make a publish refusal.
   *
   * @param message - What went wrong.
   * @param options - The code, why it is refused, and the facts behind it.
   */
  constructor(message: string, options: PublishErrorOptions) {
    super(message);
    this.code = options.code;
    this.reason = options.reason;
    this.facts = options.details;
    this.forAdvice = options.advice;
  }

  /**
   * The facts a `--json` reader gets, as the refusal was made with them.
   *
   * @returns The facts, none when it was made with none.
   */
  override get details(): Readonly<Record<string, unknown>> {
    return this.facts ?? {};
  }

  /**
   * The facts the CLI's wording reads and a report does not show.
   *
   * @returns The facts, none when it was made with none.
   */
  override get adviceFacts(): Readonly<Record<string, unknown>> {
    return this.forAdvice ?? {};
  }
}
