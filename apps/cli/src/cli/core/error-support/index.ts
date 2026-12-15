import type { CommandClass } from "@/lib/oclif/command-class";

import { wordedError } from "./worded";

export { wordedError };

/**
 * Advises on the errors a command lets through. A library raises a typed
 * error that states its message and its facts; the CLI adds what to do about
 * it: a hint, and the commands to run next. Each reason has one wording in this
 * folder; every other error is reported as it states itself.
 *
 * Only `BaseCommand` is built on this, so every command gets it with nothing
 * to wire.
 *
 * @param Base - The command class to extend.
 * @returns The class, with `worded`.
 */
export function ErrorSupport<TBase extends CommandClass>(Base: TBase) {
  abstract class ErrorSupportedCommand extends Base {
    /**
     * An error with the CLI's advice, or what was thrown as it was.
     *
     * @param error - What the command threw.
     * @param cwd - The folder the run acts on.
     * @returns The error its wording advises on, or `error` itself.
     */
    protected worded(error: unknown, cwd: string): unknown {
      return wordedError(error, cwd);
    }
  }

  return ErrorSupportedCommand;
}
