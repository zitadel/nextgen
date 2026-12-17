import { type ZitadelErrorCode, ZitadelLibError } from "@/lib/errors";

/**
 * Why a provider or a custom connection was refused, as the CLI words it. Each
 * reason has one wording in `src/cli/core/advice.ts`, so a new one
 * cannot be added without it.
 */
export type IdpReason =
  | "connection-setting-invalid"
  | "connection-setting-needs-oidc"
  | "connection-settings-need-oidc"
  | "connection-provider-unknown"
  | "connection-oidc-incomplete";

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
   * Make a provider refusal.
   *
   * @param message - What went wrong, with the facts it is about.
   * @param options - The code, why it was refused, and the facts behind it.
   */
  constructor(message: string, options: IdpErrorOptions) {
    super(message);
    this.code = options.code;
    this.reason = options.reason;
    this.state(options.details);
  }
}
