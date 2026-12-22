/**
 * Outcome checks for project configuration: does a change still let people
 * sign up, sign in, use their provider and their second factor, and do the
 * people who signed up before the change still get in. The checks are derived
 * from the configuration and walk the real Flow API on a throwaway project,
 * without a browser.
 *
 * The package is the engine alone. Whoever runs it says how a configuration
 * is applied ({@link Apply}): `zitadel check` applies in process, and
 * `@zitadel/testing/checks` runs the CLI.
 */
export {
  runChecks,
  type CheckGroup,
  type CheckOptions,
  type CheckReport,
  type CheckResult,
} from "./checks";
export { SoftwareAuthenticator } from "./authenticator";
export { walkFlow } from "./flow/walk";
export type { CheckName } from "./catalog";
export { ConfigurationError, externalReferencedFiles } from "./configuration";
export { IdpDouble } from "./idp";
export { listChecks, type ListedCheck, type ListOptions } from "./list";
export {
  Person,
  type CheckTarget,
  type Credential,
  type Holds,
  type JourneyIntent,
  type JourneyResult,
  type StuckStep,
} from "./login";
export type { Profile } from "./profiles";
export type { CheckPromise, Outcome } from "./promises";
export { formatReport } from "./report";
export type { CheckStatus } from "./rules";
export { ApplyRefusal, type Apply, type ApplyRequest } from "./workspace";
