import { type ZitadelErrorCode, ZitadelLibError } from "@/lib/errors";

/**
 * Why a project's files fail, as the CLI words it. Each reason has one wording
 * in `src/cli/core/error-support/project.ts`, so a new one cannot be added
 * without it.
 */
export type ProjectReason =
  | "project-config-missing"
  | "project-env-line-break"
  | "project-env-unquotable"
  | "project-secret-missing"
  | "project-server-mismatch";

/**
 * What a project failure carries beyond its message.
 */
export type ProjectErrorOptions = {
  /**
   * The error code it is reported with.
   */
  readonly code: ZitadelErrorCode;

  /**
   * Why it failed.
   */
  readonly reason: ProjectReason;

  /**
   * Structured facts about the failure, for the CLI's wording and a `--json` reader.
   */
  readonly details?: Record<string, unknown> | undefined;
};

/**
 * Anything `lib/project` fails with.
 *
 * @remarks
 * A caller catches this, or the base it extends; the CLI words it by `reason`
 * and the facts in `details`, so nothing here says what to do about it.
 */
export class ProjectError extends ZitadelLibError {
  /**
   * The class's name, which a log or a stack trace shows.
   */
  override readonly name: string = "ProjectError";

  /**
   * The error code it is reported with.
   */
  override readonly code: ZitadelErrorCode;

  /**
   * Why it failed.
   */
  override readonly reason: ProjectReason;

  /**
   * Structured facts about the failure, for the CLI's wording and a `--json` reader.
   */
  private readonly facts: Record<string, unknown> | undefined;

  /**
   * Make a project failure.
   *
   * @param message - What went wrong.
   * @param options - The code, why it failed, and the facts behind it.
   */
  constructor(message: string, options: ProjectErrorOptions) {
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
