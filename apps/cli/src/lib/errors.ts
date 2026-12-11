/**
 * A failure the CLI explains itself: what went wrong, and what to do about it.
 * Anything else that is thrown is a bug or a failure of the server, and is
 * reported as it came.
 */
export class CliError extends Error {
  /** Stable, for a caller that reads `--json`. */
  readonly code: string;
  /** What to do next, when there is something to do. */
  readonly hint: string | undefined;
  /** What the server listed, one line each, when it refused a change. */
  readonly details: readonly string[];

  constructor(
    code: string,
    message: string,
    options: { hint?: string; details?: readonly string[] } = {},
  ) {
    super(message);
    this.name = "CliError";
    this.code = code;
    this.hint = options.hint;
    this.details = options.details ?? [];
  }
}
