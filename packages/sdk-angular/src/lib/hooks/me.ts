import type { ZitadelResourceOptions } from "@zitadel/sdk-core/session";
import { bindResource } from "./bind-resource.js";

/**
 * Reads the signed-in user's own profile.
 *
 * It must run in an injection context. Each field of the result is a signal, and `refresh` reads
 * it again.
 *
 * @param options - Optional request parameters, passed to the read.
 * @returns The read's snapshot as signals, and `refresh`.
 */
export function injectMyProfile(options?: ZitadelResourceOptions["myProfile"]) {
  return bindResource("injectMyProfile", "myProfile", options);
}

/**
 * Reads the schema that describes the signed-in user's profile.
 *
 * It must run in an injection context. Each field of the result is a signal, and `refresh` reads
 * it again.
 *
 * @param options - Optional request parameters, passed to the read.
 * @returns The read's snapshot as signals, and `refresh`.
 */
export function injectMyUserSchema(options?: ZitadelResourceOptions["myUserSchema"]) {
  return bindResource("injectMyUserSchema", "myUserSchema", options);
}

/**
 * Reads the details of the current session.
 *
 * It must run in an injection context. Each field of the result is a signal, and `refresh` reads
 * it again.
 *
 * @param options - Optional request parameters, passed to the read.
 * @returns The read's snapshot as signals, and `refresh`.
 */
export function injectMySessionDetails(options?: ZitadelResourceOptions["mySessionDetails"]) {
  return bindResource("injectMySessionDetails", "mySessionDetails", options);
}

/**
 * Lists the signed-in user's sessions.
 *
 * It must run in an injection context. Each field of the result is a signal, and `refresh` reads
 * it again.
 *
 * @param options - Optional request parameters, passed to the read.
 * @returns The read's snapshot as signals, and `refresh`.
 */
export function injectMySessions(options?: ZitadelResourceOptions["mySessions"]) {
  return bindResource("injectMySessions", "mySessions", options);
}

/**
 * Lists the signed-in user's passkeys.
 *
 * It must run in an injection context. Each field of the result is a signal, and `refresh` reads
 * it again.
 *
 * @param options - Optional request parameters, passed to the read.
 * @returns The read's snapshot as signals, and `refresh`.
 */
export function injectMyPasskeys(options?: ZitadelResourceOptions["myPasskeys"]) {
  return bindResource("injectMyPasskeys", "myPasskeys", options);
}

/**
 * Lists the identity provider links of the signed-in user.
 *
 * It must run in an injection context. Each field of the result is a signal, and `refresh` reads
 * it again.
 *
 * @param options - Optional request parameters, passed to the read.
 * @returns The read's snapshot as signals, and `refresh`.
 */
export function injectMyIdentityLinks(options?: ZitadelResourceOptions["myIdentityLinks"]) {
  return bindResource("injectMyIdentityLinks", "myIdentityLinks", options);
}

/**
 * Lists the consents the signed-in user has given.
 *
 * It must run in an injection context. Each field of the result is a signal, and `refresh` reads
 * it again.
 *
 * @param options - Optional request parameters, passed to the read.
 * @returns The read's snapshot as signals, and `refresh`.
 */
export function injectMyConsents(options?: ZitadelResourceOptions["myConsents"]) {
  return bindResource("injectMyConsents", "myConsents", options);
}

/**
 * Reads the state of the signed-in user's password.
 *
 * It must run in an injection context. Each field of the result is a signal, and `refresh` reads
 * it again.
 *
 * @param options - Optional request parameters, passed to the read.
 * @returns The read's snapshot as signals, and `refresh`.
 */
export function injectMyPasswordState(options?: ZitadelResourceOptions["myPasswordState"]) {
  return bindResource("injectMyPasswordState", "myPasswordState", options);
}

/**
 * Lists the signed-in user's personal access tokens.
 *
 * It must run in an injection context. Each field of the result is a signal, and `refresh` reads
 * it again.
 *
 * @param options - Optional request parameters, passed to the read.
 * @returns The read's snapshot as signals, and `refresh`.
 */
export function injectMyAccessTokens(options?: ZitadelResourceOptions["myAccessTokens"]) {
  return bindResource("injectMyAccessTokens", "myAccessTokens", options);
}

/**
 * Lists the teams the signed-in user belongs to.
 *
 * It must run in an injection context. Each field of the result is a signal, and `refresh` reads
 * it again.
 *
 * @param options - Optional request parameters, passed to the read.
 * @returns The read's snapshot as signals, and `refresh`.
 */
export function injectMyTeams(options?: ZitadelResourceOptions["myTeams"]) {
  return bindResource("injectMyTeams", "myTeams", options);
}

/**
 * Lists the projects the signed-in user can reach.
 *
 * It must run in an injection context. Each field of the result is a signal, and `refresh` reads
 * it again.
 *
 * @param options - Optional request parameters, passed to the read.
 * @returns The read's snapshot as signals, and `refresh`.
 */
export function injectMyProjects(options?: ZitadelResourceOptions["myProjects"]) {
  return bindResource("injectMyProjects", "myProjects", options);
}
