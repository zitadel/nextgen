import { interpolate } from "@/cli/core/refusal";
import { toZitadelError, ZitadelError, ZitadelLibError } from "@/lib/errors";
import type { CommandClass } from "@/lib/oclif/command-class";

import { BACKEND_WORDINGS } from "./backend";
import { ERRNO_WORDINGS } from "./errno";
import type { Advice, Wordings } from "./wording";
import { ENVIRONMENT_WORDINGS } from "./environment";
import { IDP_WORDINGS } from "./idp";
import { NO_ADVICE_WORDINGS } from "./no-advice";
import { PROJECT_WORDINGS } from "./project";
import { SERVER_URL_WORDINGS } from "./server-url";
import { SIGN_IN_WORDINGS } from "./sign-in";
import { PUBLISH_WORDINGS } from "./publish";
import { SYNC_WORDINGS } from "./sync";
import { TTL_WORDINGS } from "./ttl";
import { ZITADEL_WORDINGS } from "./zitadel";

const PACKAGE_WORDINGS: readonly Readonly<Record<string, Wordings<string>[string]>>[] = [
  BACKEND_WORDINGS,
  ENVIRONMENT_WORDINGS,
  IDP_WORDINGS,
  NO_ADVICE_WORDINGS,
  PROJECT_WORDINGS,
  SERVER_URL_WORDINGS,
  SIGN_IN_WORDINGS,
  PUBLISH_WORDINGS,
  SYNC_WORDINGS,
  TTL_WORDINGS,
  ZITADEL_WORDINGS,
];

const WORDED_REASONS = PACKAGE_WORDINGS.flatMap((table) => {
  return Object.entries(table);
});

const REASONS_WORDED_TWICE = WORDED_REASONS.map(([reason]) => {
  return reason;
}).filter((reason, index, reasons) => {
  return reasons.indexOf(reason) !== index;
});

if (REASONS_WORDED_TWICE.length > 0) {
  throw new Error(`Two packages word the same reason: ${REASONS_WORDED_TWICE.join(", ")}`);
}

/**
 * Every lib package's wordings, by reason. A reason belongs to one package, so
 * a reason two packages word fails when this module loads.
 */
const WORDINGS: Readonly<Record<string, Wordings<string>[string]>> =
  Object.fromEntries(WORDED_REASONS);

/**
 * A lib error with the CLI's advice, or what was thrown as it was.
 *
 * @param error - What was thrown.
 * @param cwd - The folder the run acts on.
 * @returns The error its reason's wording advises on, or `error` itself.
 */
export function wordedError(error: unknown, cwd: string): unknown {
  if (error instanceof ZitadelLibError) {
    const wording = WORDINGS[error.reason];
    if (wording === undefined) {
      return error;
    }
    const advice: Advice = typeof wording === "function" ? wording(error, cwd) : wording;

    return advised(toZitadelError(error), advice, {
      ...Object.fromEntries(Object.entries(error)),
      ...error.details,
      ...error.adviceFacts,
      message: error.message,
    });
  }
  if (error instanceof Error && "code" in error && typeof error.code === "string") {
    const advice = ERRNO_WORDINGS[error.code];

    return advice === undefined ? error : advised(toZitadelError(error), advice, {});
  }

  return error;
}

/**
 * A failure with the advice for it.
 *
 * @param failure - The failure as the CLI reports it, without advice.
 * @param advice - What the CLI says of it.
 * @param values - What the hint's `{name}` placeholders are filled from.
 * @returns The failure with its hint and next commands.
 */
function advised(
  failure: ZitadelError,
  advice: Advice,
  values: Readonly<Record<string, unknown>>,
): ZitadelError {
  const filled = { ...values, ...advice.values };

  return new ZitadelError(failure.code, failure.message, {
    ...(advice.hint === undefined ? {} : { hint: interpolate(advice.hint, filled) }),
    ...(advice.next === undefined ? {} : { nextCommands: advice.next }),
    ...(failure.details === undefined ? {} : { details: failure.details }),
  });
}

/**
 * Advises on the lib errors a command lets through. A library raises a typed
 * error that states its message and its facts; the CLI adds what to do about
 * it: a hint, and the commands to run next. Each class that needs that has one
 * wording in this folder, for exactly that class; every other lib error is
 * reported as it states itself.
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
     * A lib error with the CLI's advice, or what was thrown as it was.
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
