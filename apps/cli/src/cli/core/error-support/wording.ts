import type { Placeholders } from "@/cli/core/refusal";
import type { ZitadelLibError } from "@/lib/errors";
import type { Suggested } from "@/lib/suggestion";

/**
 * What the CLI says of one reason a lib error states beyond what the error
 * says of itself: the hint that goes with it and the commands to run next.
 * The message and the facts are the error's own; a library never says what to
 * do about a failure.
 */
export type Advice = Readonly<{
  /** The hint, `{name}` filled from the error's fields, its details, its message and `values`. */
  hint?: string;
  /** What to run next. */
  next?: readonly Suggested[];
  /** Values the hint is filled from, worked out from the error and the folder the run acts on. */
  values?: Placeholders;
}>;

/**
 * What works out the advice of a reason from the error and the folder the run
 * acts on. Written as a method so a package's wording may take its own error
 * class, which the one table of every package's wordings then holds.
 *
 * @typeParam E - The package's error class.
 */
export type Derive<E extends Error> = {
  derive(error: E, cwd: string): Advice;
}["derive"];

/**
 * The wording of every reason a package states: either the advice itself, or
 * what works it out from the error and the folder the run acts on, for words
 * that need a path quoted for a shell or a follow-up aimed at another folder.
 *
 * @typeParam Reason - The package's closed set of reasons; each must have a wording.
 * @typeParam E - The package's error class.
 */
export type Wordings<Reason extends string, E extends Error = ZitadelLibError> = {
  readonly [R in Reason]: Advice | Derive<E>;
};
