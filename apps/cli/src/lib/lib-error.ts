import type { ZitadelErrorCode } from "./errors";
import { snake } from "./names";

export type { ZitadelErrorCode };

/**
 * The fields every error carries that are not facts about what failed: the
 * report states them in its own fields, or not at all.
 */
const UNSPOKEN: ReadonlySet<string> = new Set([
  "name",
  "stack",
  "cause",
  "code",
  "message",
  "reason",
]);

/**
 * The base of every error a library package raises on purpose.
 *
 * @remarks
 * A library states facts: what failed, in a message, and the values it is
 * about, as fields. It never says what to do about it. Every hint and every
 * command to run next is the CLI's, written once in `src/cli/core/error-support.ts`
 * under the `reason` the error states.
 */
export abstract class ZitadelLibError extends Error {
  /** The stable product code the failure is reported with; a subclass states its own. */
  abstract readonly code: ZitadelErrorCode;

  /**
   * Which condition this is, in the package's own closed set of reasons. The
   * CLI keys what it says about the failure by it, so a reason with no
   * wording is a compile error there.
   */
  abstract readonly reason: string;

  /**
   * Make a package failure.
   *
   * @param message - What went wrong, with the facts it is about.
   * @param cause - The failure this one wraps, when it wraps one.
   */
  constructor(message: string, cause?: unknown) {
    super(
      message,
      cause === undefined
        ? undefined
        : {
            cause,
          },
    );
    this.name = new.target.name;
  }

  /**
   * Facts only the CLI's wording reads, never shown in a report: what a hint
   * needs and a `--json` reader has no use for. A subclass that has such
   * facts states them.
   *
   * @returns The facts, by name.
   */
  get adviceFacts(): Readonly<Record<string, unknown>> {
    return {};
  }

  /**
   * The facts a report shows of the failure: each field the error has a value
   * for, keyed in snake_case, apart from those every error carries. A subclass
   * whose report shows other facts states its own.
   *
   * @returns The facts, by name.
   */
  get details(): Readonly<Record<string, unknown>> {
    return Object.fromEntries(
      Object.entries(this)
        .filter(([key, value]) => {
          return !UNSPOKEN.has(key) && value !== undefined;
        })
        .map(([key, value]) => {
          return [snake(key), value];
        }),
    );
  }
}
