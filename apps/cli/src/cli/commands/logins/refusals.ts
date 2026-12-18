import { type Refusal, refusalError } from "@/cli/core/refusal";
import { loginRefusal, reasonLines } from "@/lib/login-updates";
import { escapeControlCharacters } from "@/lib/terminal-text";

/** How a failed update of a Login is reported, with the reasons. */
const NOT_UPDATED_REFUSAL = {
  code: "E_VALIDATION",
  message: "Could not update {login}. Nothing changed.{reasons}",
  hint: "Save a fix for what is listed, then update the Login again.",
} as const satisfies Refusal;

/** How a dry run of an update that would fail is reported, with the reasons. */
const WOULD_FAIL_REFUSAL = {
  code: "E_VALIDATION",
  message: "An update of {login} would fail. Nothing would change.{reasons}",
  hint: "Save a fix for what is listed, then update the Login again.",
} as const satisfies Refusal;

/** How an update on top of a Login that changed meanwhile is reported. */
const CHANGED_MEANWHILE_REFUSAL = {
  code: "E_CONFLICT",
  message: "{login} was not updated. It changed since the version you named",
  hint: "Its version is now {current}.",
} as const satisfies Refusal;

/** How any other refusal of a Login request is reported. */
const REFUSED_REFUSAL = {
  code: "E_VALIDATION",
  message: "{reason}",
} as const satisfies Refusal;

/**
 * The refusal a failed Login request is reported as.
 *
 * @param login - The Login the request named.
 * @param error - What the request threw.
 * @param dryRun - Whether the request only checked.
 * @returns The refusal, or the error itself when the server said something else.
 */
export function refused(login: string, error: unknown, dryRun = false): unknown {
  const refusal = loginRefusal(error);
  if (refusal === undefined) {
    return error;
  }
  if (refusal.code === "integrity.would_break") {
    return refusalError(
      {
        ...(dryRun ? WOULD_FAIL_REFUSAL : NOT_UPDATED_REFUSAL),
        details: { reasons: refusal.reasons },
      },
      { login, reasons: `\n${reasonLines(refusal.reasons).join("\n")}` },
    );
  }
  if (refusal.code === "integrity.version_conflict") {
    return refusalError(
      { ...CHANGED_MEANWHILE_REFUSAL, details: { version: refusal.version ?? "" } },
      { login, current: refusal.version || "none yet" },
    );
  }

  return refusalError(REFUSED_REFUSAL, { reason: escapeControlCharacters(refusal.message) });
}
