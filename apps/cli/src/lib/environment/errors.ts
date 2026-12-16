import { type ZitadelErrorCode, ZitadelLibError } from "@/lib/errors";

/**
 * Why an environment failed to resolve or to provide a value, as the CLI words
 * it. Each reason has one wording in
 * `src/cli/core/advice.ts`, so a new one cannot be added
 * without it.
 */
export type EnvironmentReason =
  | "environment-flags-conflict"
  | "environment-config-dir-missing"
  | "environment-file-missing"
  | "environment-name-invalid"
  | "environment-server-invalid"
  | "environment-variable-missing"
  | "environment-project-missing";

/**
 * What an environment failure carries beyond its message.
 */
export type EnvironmentErrorOptions = {
  /**
   * The error code it is reported with.
   */
  readonly code: ZitadelErrorCode;

  /**
   * Why it failed.
   */
  readonly reason: EnvironmentReason;

  /**
   * Structured facts about the failure, for the CLI's wording and a `--json` reader.
   */
  readonly details?: Record<string, unknown> | undefined;

  /**
   * Facts only the CLI's wording reads; a report does not show them.
   */
  readonly advice?: Record<string, unknown> | undefined;
};

/**
 * Anything `lib/environment` fails with.
 *
 * @remarks
 * A caller catches this, or the base it extends; the CLI words it by `reason`
 * and the facts in `details`, so nothing here says what to do about it.
 */
export class EnvironmentError extends ZitadelLibError {
  /**
   * The class's name, which a log or a stack trace shows.
   */
  override readonly name: string = "EnvironmentError";

  /**
   * The error code it is reported with.
   */
  override readonly code: ZitadelErrorCode;

  /**
   * Why it failed.
   */
  override readonly reason: EnvironmentReason;

  /**
   * Structured facts about the failure, for the CLI's wording and a `--json` reader.
   */
  private readonly facts: Record<string, unknown> | undefined;

  /**
   * Facts only the CLI's wording reads.
   */
  private readonly forAdvice: Record<string, unknown> | undefined;

  /**
   * Make an environment failure.
   *
   * @param message - What went wrong.
   * @param options - The code, why it failed, and the facts behind it.
   */
  constructor(message: string, options: EnvironmentErrorOptions) {
    super(message);
    this.code = options.code;
    this.reason = options.reason;
    this.facts = options.details;
    this.forAdvice = options.advice;
  }

  /**
   * The facts a `--json` reader gets, as the failure was made with them.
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
