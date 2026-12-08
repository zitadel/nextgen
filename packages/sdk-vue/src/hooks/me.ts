import type { ZitadelResourceOptions } from "@zitadel/sdk-core/session";

import { bindResource } from "./bind-resource.js";

/**
 * Reads the signed-in user's own profile as refs, and `refresh`. The store reads the project that `configureZitadel()` set up.
 *
 * @param options - Optional parameters for the read.
 * @returns The resource's fields as refs, and `refresh`.
 */
export function useMyProfile(options?: ZitadelResourceOptions["myProfile"]) {
  return bindResource("useMyProfile", "myProfile", options);
}

/**
 * Reads the schema describing the signed-in user's own fields as refs, and `refresh`. The store reads the project that `configureZitadel()` set up.
 *
 * @param options - Optional parameters for the read.
 * @returns The resource's fields as refs, and `refresh`.
 */
export function useMyUserSchema(options?: ZitadelResourceOptions["myUserSchema"]) {
  return bindResource("useMyUserSchema", "myUserSchema", options);
}

/**
 * Reads the details of the signed-in user's current session as refs, and `refresh`. The store reads the project that `configureZitadel()` set up.
 *
 * @param options - Optional parameters for the read.
 * @returns The resource's fields as refs, and `refresh`.
 */
export function useMySessionDetails(options?: ZitadelResourceOptions["mySessionDetails"]) {
  return bindResource("useMySessionDetails", "mySessionDetails", options);
}

/**
 * Reads the signed-in user's own sessions as refs, and `refresh`. The store reads the project that `configureZitadel()` set up.
 *
 * @param options - Optional parameters for the read.
 * @returns The resource's fields as refs, and `refresh`.
 */
export function useMySessions(options?: ZitadelResourceOptions["mySessions"]) {
  return bindResource("useMySessions", "mySessions", options);
}

/**
 * Reads the signed-in user's own passkeys as refs, and `refresh`. The store reads the project that `configureZitadel()` set up.
 *
 * @param options - Optional parameters for the read.
 * @returns The resource's fields as refs, and `refresh`.
 */
export function useMyPasskeys(options?: ZitadelResourceOptions["myPasskeys"]) {
  return bindResource("useMyPasskeys", "myPasskeys", options);
}

/**
 * Reads the signed-in user's linked external identities as refs, and `refresh`. The store reads the project that `configureZitadel()` set up.
 *
 * @param options - Optional parameters for the read.
 * @returns The resource's fields as refs, and `refresh`.
 */
export function useMyIdentityLinks(options?: ZitadelResourceOptions["myIdentityLinks"]) {
  return bindResource("useMyIdentityLinks", "myIdentityLinks", options);
}

/**
 * Reads the consents the signed-in user has given as refs, and `refresh`. The store reads the project that `configureZitadel()` set up.
 *
 * @param options - Optional parameters for the read.
 * @returns The resource's fields as refs, and `refresh`.
 */
export function useMyConsents(options?: ZitadelResourceOptions["myConsents"]) {
  return bindResource("useMyConsents", "myConsents", options);
}

/**
 * Reads whether the signed-in user has a password and its state as refs, and `refresh`. The store reads the project that `configureZitadel()` set up.
 *
 * @param options - Optional parameters for the read.
 * @returns The resource's fields as refs, and `refresh`.
 */
export function useMyPasswordState(options?: ZitadelResourceOptions["myPasswordState"]) {
  return bindResource("useMyPasswordState", "myPasswordState", options);
}

/**
 * Reads the signed-in user's own personal access tokens as refs, and `refresh`. The store reads the project that `configureZitadel()` set up.
 *
 * @param options - Optional parameters for the read.
 * @returns The resource's fields as refs, and `refresh`.
 */
export function useMyAccessTokens(options?: ZitadelResourceOptions["myAccessTokens"]) {
  return bindResource("useMyAccessTokens", "myAccessTokens", options);
}

/**
 * Reads the teams the signed-in user belongs to as refs, and `refresh`. The store reads the project that `configureZitadel()` set up.
 *
 * @param options - Optional parameters for the read.
 * @returns The resource's fields as refs, and `refresh`.
 */
export function useMyTeams(options?: ZitadelResourceOptions["myTeams"]) {
  return bindResource("useMyTeams", "myTeams", options);
}

/**
 * Reads the projects the signed-in user can reach as refs, and `refresh`. The store reads the project that `configureZitadel()` set up.
 *
 * @param options - Optional parameters for the read.
 * @returns The resource's fields as refs, and `refresh`.
 */
export function useMyProjects(options?: ZitadelResourceOptions["myProjects"]) {
  return bindResource("useMyProjects", "myProjects", options);
}
