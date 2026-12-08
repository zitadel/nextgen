import type { ZitadelResourceOptions } from "@zitadel/sdk-core/session";

import { bindResource } from "./bind-resource.js";

/**
 * Reads the signed-in user's own profile, for an app's own UI. The store reads the project that `configureZitadel()` set up.
 *
 * Inside a component the readable starts at `loading`, the value the server rendered, and takes the
 * store's answer one microtask later, so the page hydrates.
 *
 * @param options - The optional parameters of the read.
 * @returns A readable of the result, with `refresh`.
 */
export function useMyProfile(options?: ZitadelResourceOptions["myProfile"]) {
  return bindResource("useMyProfile", "myProfile", options);
}

/**
 * Reads the schema of the signed-in user's own profile, for an app's own UI. The store reads the project that `configureZitadel()` set up.
 *
 * Inside a component the readable starts at `loading`, the value the server rendered, and takes the
 * store's answer one microtask later, so the page hydrates.
 *
 * @param options - The optional parameters of the read.
 * @returns A readable of the result, with `refresh`.
 */
export function useMyUserSchema(options?: ZitadelResourceOptions["myUserSchema"]) {
  return bindResource("useMyUserSchema", "myUserSchema", options);
}

/**
 * Reads the details of the current session, for an app's own UI. The store reads the project that `configureZitadel()` set up.
 *
 * Inside a component the readable starts at `loading`, the value the server rendered, and takes the
 * store's answer one microtask later, so the page hydrates.
 *
 * @param options - The optional parameters of the read.
 * @returns A readable of the result, with `refresh`.
 */
export function useMySessionDetails(options?: ZitadelResourceOptions["mySessionDetails"]) {
  return bindResource("useMySessionDetails", "mySessionDetails", options);
}

/**
 * Reads the signed-in user's sessions, for an app's own UI. The store reads the project that `configureZitadel()` set up.
 *
 * Inside a component the readable starts at `loading`, the value the server rendered, and takes the
 * store's answer one microtask later, so the page hydrates.
 *
 * @param options - The optional parameters of the read.
 * @returns A readable of the result, with `refresh`.
 */
export function useMySessions(options?: ZitadelResourceOptions["mySessions"]) {
  return bindResource("useMySessions", "mySessions", options);
}

/**
 * Reads the signed-in user's passkeys, for an app's own UI. The store reads the project that `configureZitadel()` set up.
 *
 * Inside a component the readable starts at `loading`, the value the server rendered, and takes the
 * store's answer one microtask later, so the page hydrates.
 *
 * @param options - The optional parameters of the read.
 * @returns A readable of the result, with `refresh`.
 */
export function useMyPasskeys(options?: ZitadelResourceOptions["myPasskeys"]) {
  return bindResource("useMyPasskeys", "myPasskeys", options);
}

/**
 * Reads the identity provider links on the signed-in user's account, for an app's own UI. The store reads the project that `configureZitadel()` set up.
 *
 * Inside a component the readable starts at `loading`, the value the server rendered, and takes the
 * store's answer one microtask later, so the page hydrates.
 *
 * @param options - The optional parameters of the read.
 * @returns A readable of the result, with `refresh`.
 */
export function useMyIdentityLinks(options?: ZitadelResourceOptions["myIdentityLinks"]) {
  return bindResource("useMyIdentityLinks", "myIdentityLinks", options);
}

/**
 * Reads the consents the signed-in user has granted, for an app's own UI. The store reads the project that `configureZitadel()` set up.
 *
 * Inside a component the readable starts at `loading`, the value the server rendered, and takes the
 * store's answer one microtask later, so the page hydrates.
 *
 * @param options - The optional parameters of the read.
 * @returns A readable of the result, with `refresh`.
 */
export function useMyConsents(options?: ZitadelResourceOptions["myConsents"]) {
  return bindResource("useMyConsents", "myConsents", options);
}

/**
 * Reads whether and how the signed-in user's password is set, for an app's own UI. The store reads the project that `configureZitadel()` set up.
 *
 * Inside a component the readable starts at `loading`, the value the server rendered, and takes the
 * store's answer one microtask later, so the page hydrates.
 *
 * @param options - The optional parameters of the read.
 * @returns A readable of the result, with `refresh`.
 */
export function useMyPasswordState(options?: ZitadelResourceOptions["myPasswordState"]) {
  return bindResource("useMyPasswordState", "myPasswordState", options);
}

/**
 * Reads the signed-in user's personal access tokens, for an app's own UI. The store reads the project that `configureZitadel()` set up.
 *
 * Inside a component the readable starts at `loading`, the value the server rendered, and takes the
 * store's answer one microtask later, so the page hydrates.
 *
 * @param options - The optional parameters of the read.
 * @returns A readable of the result, with `refresh`.
 */
export function useMyAccessTokens(options?: ZitadelResourceOptions["myAccessTokens"]) {
  return bindResource("useMyAccessTokens", "myAccessTokens", options);
}

/**
 * Reads the teams the signed-in user belongs to, for an app's own UI. The store reads the project that `configureZitadel()` set up.
 *
 * Inside a component the readable starts at `loading`, the value the server rendered, and takes the
 * store's answer one microtask later, so the page hydrates.
 *
 * @param options - The optional parameters of the read.
 * @returns A readable of the result, with `refresh`.
 */
export function useMyTeams(options?: ZitadelResourceOptions["myTeams"]) {
  return bindResource("useMyTeams", "myTeams", options);
}

/**
 * Reads the projects the signed-in user can reach, for an app's own UI. The store reads the project that `configureZitadel()` set up.
 *
 * Inside a component the readable starts at `loading`, the value the server rendered, and takes the
 * store's answer one microtask later, so the page hydrates.
 *
 * @param options - The optional parameters of the read.
 * @returns A readable of the result, with `refresh`.
 */
export function useMyProjects(options?: ZitadelResourceOptions["myProjects"]) {
  return bindResource("useMyProjects", "myProjects", options);
}
