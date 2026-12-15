import { type ZitadelErrorCode, ZitadelLibError } from "@/lib/lib-error";

/**
 * What went wrong with a local server, as a closed set a command can switch
 * on. The package names the failure; the command that catches it decides what
 * to tell the reader to do about it.
 */
export type LocalServerErrorKind =
  | "not-running"
  | "not-responding"
  | "not-started"
  | "record-unreadable"
  | "record-malformed"
  | "admin-unreadable"
  | "admin-malformed"
  | "admin-not-found"
  | "env-unreadable"
  | "package-missing"
  | "cannot-launch"
  | "docker-failed"
  | "start-in-progress"
  | "session-exchange-failed"
  | "platform-missing"
  | "processes-did-not-stop"
  | "server-did-not-stop"
  | "permit-mismatch"
  | "processes-unlistable"
  | "docker-unavailable"
  | "no-free-port"
  | "port-in-use"
  | "server-did-not-start";

/**
 * A failure of the local server's own files, processes or sign-in.
 *
 * It carries a message and the facts behind it, and no advice: which command
 * to run next is the CLI's to say, from the {@link reason}, in
 * `src/cli/core/error-support.ts`.
 */
export class LocalServerError extends ZitadelLibError {
  /** The error code the CLI reports it under. */
  override readonly code: ZitadelErrorCode;

  /** Which failure this is. */
  readonly kind: LocalServerErrorKind;

  private readonly facts: unknown;

  /**
   * @param kind - Which failure this is.
   * @param code - The error code the CLI reports it under.
   * @param message - What went wrong, in one sentence.
   * @param details - The facts behind it, for a person debugging.
   */
  constructor(
    kind: LocalServerErrorKind,
    code: ZitadelErrorCode,
    message: string,
    details?: unknown,
  ) {
    super(message);
    this.code = code;
    this.kind = kind;
    this.facts = details;
  }

  /**
   * Which failure this is, as the CLI keys its wording.
   *
   * @returns The kind.
   */
  override get reason(): LocalServerErrorKind {
    return this.kind;
  }

  /**
   * The facts behind the failure.
   *
   * @returns The facts, none when it was made with none or with something that is not a record.
   */
  override get details(): Readonly<Record<string, unknown>> {
    return typeof this.facts === "object" && this.facts !== null && !Array.isArray(this.facts)
      ? Object.fromEntries(Object.entries(this.facts))
      : {};
  }
}
