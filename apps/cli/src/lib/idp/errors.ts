import { type ZitadelErrorCode, ZitadelLibError } from "@/lib/errors";

/**
 * Why a provider or a custom connection was refused, as the CLI words it. Each
 * reason has one wording in `src/cli/core/advice.ts`, so a new one
 * cannot be added without it.
 */
export type IdpReason =
  | "idp-setting-invalid"
  | "idp-setting-needs-custom"
  | "idp-settings-need-custom"
  | "idp-provider-unknown"
  | "idp-custom-incomplete";

/**
 * What an identity-provider failure carries beyond its message.
 */
export type IdpErrorOptions = {
  /**
   * The code the failure is reported with.
   */
  readonly code: ZitadelErrorCode;

  /**
   * Why it was refused.
   */
  readonly reason: IdpReason;

  /**
   * Structured facts about the refusal, for a `--json` reader.
   */
  readonly details?: Readonly<Record<string, unknown>> | undefined;
};

/**
 * Anything `lib/idp` fails with.
 *
 * @remarks
 * A caller catches this and the CLI turns it into its own error in one place.
 * It says what failed and why; what to do about it is the CLI's, by `reason`.
 */
export class IdpError extends ZitadelLibError {
  /**
   * The class's name, which a log or a stack trace shows.
   */
  override readonly name: string = "IdpError";

  /**
   * The code the failure is reported with.
   */
  override readonly code: ZitadelErrorCode;

  /**
   * Why it was refused.
   */
  override readonly reason: IdpReason;

  /**
   * Structured facts about the refusal, for a `--json` reader.
   */
  private readonly facts: Readonly<Record<string, unknown>> | undefined;

  /**
   * Make a provider refusal.
   *
   * @param message - What went wrong, with the facts it is about.
   * @param options - The code, why it was refused, and the facts behind it.
   */
  constructor(message: string, options: IdpErrorOptions) {
    super(message);
    this.code = options.code;
    this.reason = options.reason;
    this.facts = options.details;
  }

  /**
   * The facts a `--json` reader gets, as the refusal was made with them.
   *
   * @returns The facts, none when it was made with none.
   */
  override get details(): Readonly<Record<string, unknown>> {
    return this.facts ?? {};
  }
}
