import { type ZitadelErrorCode, ZitadelLibError } from "@/lib/lib-error";

/**
 * Why the checks could not start: the folder has no configuration
 * (`checks-no-configuration`), the baseline it is to be compared with cannot
 * be found (`checks-no-baseline`), a file of either cannot be read as what it
 * must be (`checks-unreadable`), the server the checks start for themselves
 * did not come up (`checks-no-server`), or the login is one an app draws and
 * the app did not start (`checks-no-app`) or there is no browser to walk it
 * with (`checks-no-browser`).
 */
export type ChecksReason =
  | "checks-no-configuration"
  | "checks-no-baseline"
  | "checks-unreadable"
  | "checks-no-server"
  | "checks-no-app"
  | "checks-no-browser";

/** The error code each reason is reported with. */
const CODES: Readonly<Record<ChecksReason, ZitadelErrorCode>> = {
  "checks-no-configuration": "E_VALIDATION",
  "checks-no-baseline": "E_VALIDATION",
  "checks-unreadable": "E_VALIDATION",
  "checks-no-server": "E_NETWORK",
  "checks-no-app": "E_VALIDATION",
  "checks-no-browser": "E_VALIDATION",
};

/**
 * The checks could not start, for a reason the developer can act on. The
 * message says what is missing or wrong, in words for them. A check that
 * fails is never this: it is a result, which the report carries.
 */
export class ChecksError extends ZitadelLibError {
  /** The class's name, which a log or a stack trace shows. */
  override readonly name: string = "ChecksError";

  /** The error code it is reported with. */
  override readonly code: ZitadelErrorCode;

  /** Which of the reasons it is. */
  override readonly reason: ChecksReason;

  /**
   * @param reason - Which of the reasons it is.
   * @param message - What is missing or wrong, in words for the developer.
   * @param details - The facts behind it, for a person debugging: what a server or an app that did not start printed.
   */
  constructor(reason: ChecksReason, message: string, details?: Readonly<Record<string, unknown>>) {
    super(message);
    this.code = CODES[reason];
    this.reason = reason;
    this.state(details);
  }
}
