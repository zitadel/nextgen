import { type Refusal, refusalError } from "@/cli/core/refusal";
import { loginRefusal, problemLines } from "@/lib/login-updates";
import { escapeControlCharacters } from "@/lib/terminal-text";

/** How a Login that cannot take what was saved is reported, with what stops it. */
const NOT_UPDATED_REFUSAL = {
  code: "E_VALIDATION",
  message: "{login} was not updated. It keeps serving what it served.{problems}",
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
 * @returns The refusal, or the error itself when the server said something else.
 */
export function refused(login: string, error: unknown): unknown {
  const refusal = loginRefusal(error);
  if (refusal === undefined) {
    return error;
  }
  if (refusal.code === "integrity.would_break") {
    return refusalError(
      { ...NOT_UPDATED_REFUSAL, details: { failures: refusal.problems } },
      { login, problems: `\n${problemLines(refusal.problems).join("\n")}` },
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
