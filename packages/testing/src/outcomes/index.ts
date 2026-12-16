/**
 * Login outcome checks: does a change to a project's login still let people
 * sign up, sign in, use their provider and their second factor, and do the
 * people who signed up before the change still get in. The checks are derived
 * from the configuration and walk the real Flow API on a throwaway project,
 * without a browser. They are the checks `zitadel check` runs; this entry
 * runs them from a test or a script, on an instance the kit booted.
 *
 * @example
 * import { formatReport, runOutcomeChecks } from "@zitadel/testing/outcomes";
 *
 * const report = await runOutcomeChecks({
 *   configDir: ".",
 *   baselineDir: "/tmp/before",
 *   baseUrl: "http://localhost:8080",
 * });
 * console.log(formatReport(report));
 */
import {
  runOutcomeChecks as run,
  type OutcomeCheckOptions as EngineOptions,
  type OutcomeReport,
} from "@zitadel/login-checks";

import { deployWithCli } from "./deploy";

/** What a run is given. Each configuration is deployed with `zitadel deploy`. */
export type OutcomeCheckOptions = Omit<EngineOptions, "deploy">;

/**
 * Check a change to a project's login by its outcomes: can people sign up,
 * sign in, use their provider and their second factor, and can the people
 * who signed up before the change still get in. The checks are derived from
 * the configuration, so nobody writes them; each one walks the real Flow API
 * on a throwaway project, without a browser.
 */
export function runOutcomeChecks(options: OutcomeCheckOptions): Promise<OutcomeReport> {
  return run({ ...options, deploy: deployWithCli });
}

export {
  formatReport,
  IdpDouble,
  Person,
  SoftwareAuthenticator,
  walk,
  type CheckGroup,
  type CheckResult,
  type CheckStatus,
  type Credential,
  type Holds,
  type JourneyIntent,
  type JourneyResult,
  type LoginPromise,
  type Outcome,
  type OutcomeReport,
  type Profile,
  type StuckStep,
} from "@zitadel/login-checks";
