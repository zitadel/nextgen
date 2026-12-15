import { type ZitadelErrorCode, ZitadelLibError } from "@/lib/errors";

/**
 * Why the sync state cannot be used, as the CLI words it. Each reason has one
 * wording in `src/cli/core/error-support/sync.ts`.
 */
export type SyncStateReason = "sync-state-unreadable";

/**
 * What a sync-state failure carries beyond its message.
 */
export type SyncStateErrorOptions = {
  /**
   * The product code the failure is reported with.
   */
  readonly code: ZitadelErrorCode;

  /**
   * Why the state cannot be used.
   */
  readonly reason: SyncStateReason;

  /**
   * Structured facts about the failure, for a `--json` reader.
   */
  readonly details?: Record<string, unknown> | undefined;
};

/**
 * A sync state file that cannot be read or parsed.
 *
 * @remarks
 * It says what failed, in its message and its facts; what to do about it is the
 * CLI's, by `reason`.
 */
export class SyncStateError extends ZitadelLibError {
  /**
   * The class's name, which a log or a stack trace shows.
   */
  override readonly name: string = "SyncStateError";

  /**
   * The error code it is reported with.
   */
  override readonly code: ZitadelErrorCode;

  /**
   * Why the state cannot be used.
   */
  override readonly reason: SyncStateReason;

  /**
   * Structured facts about the failure, for a `--json` reader.
   */
  private readonly facts: Record<string, unknown> | undefined;

  /**
   * Make a sync-state failure.
   *
   * @param message - What went wrong.
   * @param options - The code, why the state cannot be used, and the facts behind it.
   */
  constructor(message: string, options: SyncStateErrorOptions) {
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
