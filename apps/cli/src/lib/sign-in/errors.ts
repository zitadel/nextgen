import { type ZitadelErrorCode, ZitadelLibError } from "@/lib/errors";

/**
 * Why a sign-in failed, as the CLI words it. Each reason has one wording in
 * `src/cli/core/error-support/sign-in.ts`, so a new one cannot be added without
 * it.
 */
export type SignInReason =
  | "sign-in-no-config-dir"
  | "sign-in-issuer-mismatch"
  | "sign-in-authorization-failed"
  | "sign-in-token-exchange-failed"
  | "sign-in-ended"
  | "sign-in-refresh-failed"
  | "sign-in-timed-out"
  | "sign-in-unreachable"
  | "sign-in-oauth-unsupported"
  | "sign-in-metadata-unusable"
  | "sign-in-no-pkce"
  | "sign-in-discovery-failed"
  | "sign-in-no-access-token";

/**
 * What a sign-in failure carries beyond its message.
 */
export type SignInErrorOptions = {
  /**
   * The code the failure is reported with.
   */
  readonly code: ZitadelErrorCode;

  /**
   * Why the sign-in failed.
   */
  readonly reason: SignInReason;

  /**
   * Structured facts about the failure, for a `--json` reader.
   */
  readonly details?: Readonly<Record<string, unknown>> | undefined;
};

/**
 * Anything `lib/sign-in` fails with.
 *
 * @remarks
 * A caller catches this and the CLI turns it into its own error in one place.
 * It says what failed and why; what to do about it is the CLI's, by `reason`.
 */
export class SignInError extends ZitadelLibError {
  /**
   * The class's name, which a log or a stack trace shows.
   */
  override readonly name: string = "SignInError";

  /**
   * The code the failure is reported with.
   */
  override readonly code: ZitadelErrorCode;

  /**
   * Why the sign-in failed.
   */
  override readonly reason: SignInReason;

  /**
   * Structured facts about the failure, for a `--json` reader.
   */
  private readonly facts: Readonly<Record<string, unknown>> | undefined;

  /**
   * Make a sign-in failure.
   *
   * @param message - What went wrong, with the facts it is about.
   * @param options - The code, why the sign-in failed, and the facts behind it.
   */
  constructor(message: string, options: SignInErrorOptions) {
    super(message);
    this.code = options.code;
    this.reason = options.reason;
    this.facts = options.details;
  }

  /**
   * The facts a `--json` reader gets, as the failure was made with them.
   *
   * @returns The facts, none when it was made with none.
   */
  override get details(): Readonly<Record<string, unknown>> {
    return this.facts ?? {};
  }
}
