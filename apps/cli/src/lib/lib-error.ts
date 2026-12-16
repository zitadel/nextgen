import type { BackendKind, BackendReason } from "./backend/errors";
import type { EnvironmentReason } from "./environment/errors";
import type { ZitadelErrorCode } from "./errors";
import type { FolderReason } from "./folder/errors";
import type { GitReason } from "./git/errors";
import type { IdpReason } from "./idp/errors";
import type { ProjectReason } from "./project/errors";
import type { PublishReason } from "./publish/errors";
import type { LocalServerErrorKind } from "./server/local/local-server-error";
import type { ServerUrlReason } from "./server/url-error";
import type { SignInReason } from "./sign-in/errors";
import type { SyncStateReason } from "./sync/errors";
import type { TtlReason } from "./ttl";
import type { QuestionReason } from "./ui/errors";
import type { UpgradeReason } from "./upgrade/errors";
import type { VariableViewReason } from "./variable/errors";
import type { ConfigReason } from "./zitadel/errors";
import { snake } from "./names";

export type { ZitadelErrorCode };

/**
 * Every reason a library error can state: the union of each package's closed
 * set. A new package adds its set here, and the CLI's table then needs a row
 * for each of its reasons.
 */
export type LibReason =
  | BackendKind
  | BackendReason
  | ConfigReason
  | EnvironmentReason
  | FolderReason
  | "json-not-an-object"
  | GitReason
  | IdpReason
  | LocalServerErrorKind
  | ProjectReason
  | PublishReason
  | QuestionReason
  | ServerUrlReason
  | SignInReason
  | SyncStateReason
  | TtlReason
  | UpgradeReason
  | VariableViewReason
  | "wizard-definition-invalid";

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
  "raised",
]);

/**
 * What only the run that hit a failure can know, by the name a row's
 * placeholder uses. The set is closed, so a misspelled name is a compile error.
 */
export type RunFacts = Readonly<{
  /** The command that runs the same thing again. */
  retry?: unknown;
  /** The command that installs the packages by hand. */
  install?: unknown;
  /** What the underlying failure said. */
  problem?: string;
  /** The processes listening on the port that is taken. */
  listeners?: unknown;
  /** The command that starts on another port. */
  alternate?: unknown;
}>;

/** What each failure's run added to it, kept off the error so no report shows it. */
const runFacts = new WeakMap<ZitadelLibError, RunFacts>();

/** The facts each failure was made with, where it was made with any. */
const stated = new WeakMap<ZitadelLibError, Readonly<Record<string, unknown>>>();

/** The facts each failure was made with for the CLI's wording alone. */
const statedForAdvice = new WeakMap<ZitadelLibError, Readonly<Record<string, unknown>>>();

/**
 * The base of every error a library package raises on purpose.
 *
 * @remarks
 * A library states facts: what failed, in a message, and the values it is
 * about, as fields. It never says what to do about it. Every hint and every
 * command to run next is the CLI's, written once in `src/cli/core/advice.ts`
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
  abstract readonly reason: LibReason;

  /**
   * The message this was raised with. `message` is not always it: oclif
   * rewrites the message of an error a flag's `parse` threw.
   */
  readonly raised: string;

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
    this.raised = message;
  }

  /**
   * States the facts of a failure that is made with them, in place of its
   * fields.
   *
   * @param details - The facts a report shows.
   * @param advice - The facts only the CLI's wording reads.
   */
  protected state(
    details: Readonly<Record<string, unknown>> | undefined,
    advice?: Readonly<Record<string, unknown>>,
  ): void {
    stated.set(this, details ?? {});
    statedForAdvice.set(this, advice ?? {});
  }

  /**
   * Adds what only the run that hit this failure knows, such as the command
   * that retries it, so the CLI's wording can name it.
   *
   * @param facts - The facts, by the name a row's placeholder uses.
   * @returns This error, to throw again.
   */
  given(facts: RunFacts): this {
    runFacts.set(this, facts);

    return this;
  }

  /**
   * What {@link given} added.
   *
   * @returns The facts, by name; none when nothing was added.
   */
  get runFacts(): RunFacts {
    return runFacts.get(this) ?? {};
  }

  /**
   * Facts only the CLI's wording reads, never shown in a report: what a hint
   * needs and a `--json` reader has no use for. A subclass that has such
   * facts states them.
   *
   * @returns The facts, by name.
   */
  get adviceFacts(): Readonly<Record<string, unknown>> {
    return statedForAdvice.get(this) ?? {};
  }

  /**
   * The facts a report shows of the failure: those a subclass stated with
   * {@link state}, else each field the error has a value for, keyed in
   * snake_case, apart from those every error carries.
   *
   * @returns The facts, by name.
   */
  get details(): Readonly<Record<string, unknown>> {
    const facts = stated.get(this);
    if (facts !== undefined) {
      return facts;
    }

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
