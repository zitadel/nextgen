/**
 * Login outcome checks: does a change to a project's login still let people
 * sign up, sign in, use their provider and their second factor, and do the
 * people who signed up before the change still get in. The checks are derived
 * from the configuration and walk the real Flow API on a throwaway project,
 * without a browser. `zitadel-check` is the command-line front.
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
export {
  runOutcomeChecks,
  type CheckGroup,
  type CheckResult,
  type OutcomeCheckOptions,
  type OutcomeReport,
} from "./checks";
export { SoftwareAuthenticator } from "./authenticator";
export { IdpDouble } from "./idp";
export {
  Person,
  walk,
  type Credential,
  type Holds,
  type JourneyIntent,
  type JourneyResult,
  type StuckStep,
} from "./journey";
export type { Profile } from "./profiles";
export type { LoginPromise, Outcome } from "./promises";
export { formatReport } from "./report";
export type { CheckStatus } from "./rules";
