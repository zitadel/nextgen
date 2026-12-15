import { interpolate } from "@/cli/core/refusal";
import { BackendError } from "@/lib/backend";
import { toZitadelError, ZitadelError, ZitadelLibError } from "@/lib/errors";
import type { CommandClass } from "@/lib/oclif/command-class";

import { backendAdvice } from "./backend";
import { ERRNO_WORDINGS } from "./errno";
import type { Advice, Wordings } from "./wording";
import { ENVIRONMENT_WORDINGS } from "./environment";
import { IDP_WORDINGS } from "./idp";
import { PROJECT_WORDINGS } from "./project";
import { SERVER_URL_WORDINGS } from "./server-url";
import { SIGN_IN_WORDINGS } from "./sign-in";
import { PUBLISH_WORDINGS } from "./publish";
import { SYNC_WORDINGS } from "./sync";
import { TTL_WORDINGS } from "./ttl";
import { ZITADEL_WORDINGS } from "./zitadel";

export type { Advice, Wordings } from "./wording";

/**
 * Every lib package's wordings, by reason. A reason belongs to one package, so
 * their order does not matter.
 */
export const WORDINGS: Readonly<Record<string, Wordings<string>[string]>> = {
  ...ENVIRONMENT_WORDINGS,
  ...IDP_WORDINGS,
  ...PROJECT_WORDINGS,
  ...SERVER_URL_WORDINGS,
  ...SIGN_IN_WORDINGS,
  ...PUBLISH_WORDINGS,
  ...SYNC_WORDINGS,
  ...TTL_WORDINGS,
  ...ZITADEL_WORDINGS,
};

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
  if (error instanceof BackendError) {
    const advice = backendAdvice(error);

    return advised(toZitadelError(error), advice, {
      ...(typeof error.details === "object" && error.details !== null ? error.details : {}),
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
