import { type ZitadelErrorCode, ZitadelLibError } from "@/lib/errors";

/**
 * Why a server address was refused, as the CLI words it. Each reason has one
 * wording in `src/cli/core/error-support/server-url.ts`, so a new one cannot be
 * added without it.
 */
export type ServerUrlReason = "server-url-invalid" | "server-url-not-http";

/**
 * What a refused server address carries beyond its message.
 */
export type ServerUrlErrorOptions = {
  /**
   * The code the failure is reported with.
   */
  readonly code: ZitadelErrorCode;

  /**
   * Why the address was refused.
   */
  readonly reason: ServerUrlReason;

  /**
   * Structured facts about the refusal, for a `--json` reader.
   */
  readonly details?: Readonly<Record<string, unknown>> | undefined;
};

/**
 * A server address that is not a usable URL.
 *
 * @remarks
 * A caller catches this and the CLI turns it into its own error in one place.
 * It says what failed and why; what to do about it is the CLI's, by `reason`.
 */
export class ServerUrlError extends ZitadelLibError {
  /**
   * The class's name, which a log or a stack trace shows.
   */
  override readonly name: string = "ServerUrlError";

  /**
   * The code the failure is reported with.
   */
  override readonly code: ZitadelErrorCode;

  /**
   * Why the address was refused.
   */
  override readonly reason: ServerUrlReason;

  /**
   * Structured facts about the refusal, for a `--json` reader.
   */
  private readonly facts: Readonly<Record<string, unknown>> | undefined;

  /**
   * Make a refused server address.
   *
   * @param message - What went wrong, with the address it is about.
   * @param options - The code, why the address was refused, and the facts behind it.
   */
  constructor(message: string, options: ServerUrlErrorOptions) {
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
