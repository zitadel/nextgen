/**
 * Outcome checks for project configuration: does a change still let people
 * sign up, sign in, use their provider and their second factor, and do the
 * people who signed up before the change still get in. The checks are derived
 * from the configuration and walk the login on a throwaway project: the real
 * Flow API, or the sign-in calls an app's server makes, without a browser, or
 * the pages of an app that draws its own. They are the checks `zitadel check`
 * runs; this entry runs them from a test or a script, on an instance the kit
 * booted.
 *
 * @example
 * import { formatReport, runChecks } from "@zitadel/testing/checks";
 *
 * const report = await runChecks({
 *   configDir: ".",
 *   baselineDir: "/tmp/before",
 *   baseUrl: "http://localhost:8080",
 * });
 * console.log(formatReport(report));
 */
import {
  runChecks as run,
  type CheckOptions as EngineOptions,
  type CheckReport,
} from "@zitadel/checks";

import { applyWithCli } from "./apply";

/** What a run is given. Each configuration is applied with the CLI. */
export type CheckOptions = Omit<EngineOptions, "apply">;

/**
 * Check a change to a project's configuration by its outcomes: can people
 * sign up, sign in, use their provider and their second factor, and can the
 * people who signed up before the change still get in. The checks are derived
 * from the configuration, so nobody writes them; each one walks the login on a
 * throwaway project.
 *
 * @throws {AppError} When `.zitadel/checks.json` names an app and it does not
 *   start, or there is no browser to walk it with.
 */
export function runChecks(options: CheckOptions): Promise<CheckReport> {
  return run({ ...options, apply: applyWithCli });
}

export {
  AppError,
  formatReport,
  IdpDouble,
  listChecks,
  Person,
  SoftwareAuthenticator,
  walkFlow,
  type CheckGroup,
  type CheckPromise,
  type CheckReport,
  type CheckResult,
  type CheckStatus,
  type CheckTarget,
  type Credential,
  type Holds,
  type JourneyIntent,
  type JourneyResult,
  type ListedCheck,
  type ListOptions,
  type Outcome,
  type Profile,
  type StuckStep,
} from "@zitadel/checks";
