import type { ZitadelResourceOptions } from "@zitadel/sdk-core/session";

import { bindResource } from "./bind-resource.js";

/**
 * Reads the signed-in user's profile, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param options - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function useMyProfile(options?: ZitadelResourceOptions["myProfile"]) {
  return bindResource("useMyProfile", "myProfile", options);
}

/**
 * Reads the schema that describes the signed-in user's fields, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param options - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function useMyUserSchema(options?: ZitadelResourceOptions["myUserSchema"]) {
  return bindResource("useMyUserSchema", "myUserSchema", options);
}

/**
 * Reads the details of the current session, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param options - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function useMySessionDetails(options?: ZitadelResourceOptions["mySessionDetails"]) {
  return bindResource("useMySessionDetails", "mySessionDetails", options);
}

/**
 * Reads the signed-in user's sessions, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param options - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function useMySessions(options?: ZitadelResourceOptions["mySessions"]) {
  return bindResource("useMySessions", "mySessions", options);
}

/**
 * Reads the signed-in user's passkeys, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param options - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function useMyPasskeys(options?: ZitadelResourceOptions["myPasskeys"]) {
  return bindResource("useMyPasskeys", "myPasskeys", options);
}

/**
 * Reads the identity provider links of the signed-in user, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param options - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function useMyIdentityLinks(options?: ZitadelResourceOptions["myIdentityLinks"]) {
  return bindResource("useMyIdentityLinks", "myIdentityLinks", options);
}

/**
 * Reads the consents the signed-in user has given, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param options - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function useMyConsents(options?: ZitadelResourceOptions["myConsents"]) {
  return bindResource("useMyConsents", "myConsents", options);
}

/**
 * Reads the state of the signed-in user's password, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param options - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function useMyPasswordState(options?: ZitadelResourceOptions["myPasswordState"]) {
  return bindResource("useMyPasswordState", "myPasswordState", options);
}

/**
 * Reads the signed-in user's personal access tokens, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param options - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function useMyAccessTokens(options?: ZitadelResourceOptions["myAccessTokens"]) {
  return bindResource("useMyAccessTokens", "myAccessTokens", options);
}

/**
 * Reads the teams the signed-in user belongs to, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param options - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function useMyTeams(options?: ZitadelResourceOptions["myTeams"]) {
  return bindResource("useMyTeams", "myTeams", options);
}

/**
 * Reads the projects the signed-in user can reach, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param options - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function useMyProjects(options?: ZitadelResourceOptions["myProjects"]) {
  return bindResource("useMyProjects", "myProjects", options);
}
