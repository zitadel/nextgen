import { type ZitadelErrorCode, ZitadelLibError } from "@/lib/errors";

/**
 * Why a typed value is refused for a variable, as the CLI words it. Each reason
 * has one wording in `src/cli/core/error-support/variable.ts`.
 */
export type VariableViewReason =
  | "variable-not-boolean"
  | "variable-not-number"
  | "variable-number-too-large";

/**
 * What a refused typed value carries beyond its message.
 */
export type VariableViewErrorOptions = {
  /**
   * The product code the failure is reported with.
   */
  readonly code: ZitadelErrorCode;

  /**
   * Why the value is refused.
   */
  readonly reason: VariableViewReason;
};

/**
 * A typed value a variable cannot hold, with what was wrong with it.
 *
 * @remarks
 * It says what was wrong, in its message; how to fix it is the CLI's, by
 * `reason`.
 */
export class VariableViewError extends ZitadelLibError {
  /**
   * The class's name, which a log or a stack trace shows.
   */
  override readonly name: string = "VariableViewError";

  /**
   * The error code it is reported with.
   */
  override readonly code: ZitadelErrorCode;

  /**
   * Why the value is refused.
   */
  override readonly reason: VariableViewReason;

  /**
   * Make a refusal of a typed value.
   *
   * @param message - What was wrong with the value.
   * @param options - The code and why the value is refused.
   */
  constructor(message: string, options: VariableViewErrorOptions) {
    super(message);
    this.code = options.code;
    this.reason = options.reason;
  }
}
