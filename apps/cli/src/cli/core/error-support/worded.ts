import { interpolate } from "@/cli/core/refusal";
import { toZitadelError, ZitadelError, ZitadelLibError } from "@/lib/errors";
import { LocalServerError } from "@/lib/server";

import { ERRNO_WORDINGS } from "./errno";
import { localServerAdvised } from "./local-server";
import { WORDINGS } from "./registry";
import type { Advice } from "./wording";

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
 * A failure with the CLI's advice, or what was thrown as it was.
 *
 * Three things carry advice: a lib error, by its reason; the local server's
 * error, by its kind; and a file-system error, by its errno. Everything else
 * is reported as it states itself.
 *
 * @param error - What was thrown.
 * @param cwd - The folder the run acts on.
 * @returns The error with its hint and next commands, or `error` itself.
 */
export function wordedError(error: unknown, cwd: string): unknown {
  if (error instanceof LocalServerError) {
    return localServerAdvised(error, cwd);
  }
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
