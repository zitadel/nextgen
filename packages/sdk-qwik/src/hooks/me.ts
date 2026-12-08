import type { ZitadelResourceOptions } from "@zitadel/sdk-core/session";

import { useBindResource } from "./bind-resource.js";

/**
 * Reads the signed-in user's own profile, for an app's own account UI.
 *
 * It binds the resource into a Qwik store that a browser-only task subscribes to, so the server
 * render stays `loading`. Read the fields in the component's JSX and call `refresh` to read again.
 *
 * @param options - The optional parameters of the read.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 */
export function useMyProfile(options?: ZitadelResourceOptions["myProfile"]) {
  return useBindResource("useMyProfile", "myProfile", options);
}

/**
 * Reads the schema that describes the signed-in user's profile, for an app's own account UI.
 *
 * It binds the resource into a Qwik store that a browser-only task subscribes to, so the server
 * render stays `loading`. Read the fields in the component's JSX and call `refresh` to read again.
 *
 * @param options - The optional parameters of the read.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 */
export function useMyUserSchema(options?: ZitadelResourceOptions["myUserSchema"]) {
  return useBindResource("useMyUserSchema", "myUserSchema", options);
}

/**
 * Reads the details of the signed-in user's current session, for an app's own account UI.
 *
 * It binds the resource into a Qwik store that a browser-only task subscribes to, so the server
 * render stays `loading`. Read the fields in the component's JSX and call `refresh` to read again.
 *
 * @param options - The optional parameters of the read.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 */
export function useMySessionDetails(options?: ZitadelResourceOptions["mySessionDetails"]) {
  return useBindResource("useMySessionDetails", "mySessionDetails", options);
}

/**
 * Reads the signed-in user's sessions, for an app's own account UI.
 *
 * It binds the resource into a Qwik store that a browser-only task subscribes to, so the server
 * render stays `loading`. Read the fields in the component's JSX and call `refresh` to read again.
 *
 * @param options - The optional parameters of the read.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 */
export function useMySessions(options?: ZitadelResourceOptions["mySessions"]) {
  return useBindResource("useMySessions", "mySessions", options);
}

/**
 * Reads the signed-in user's passkeys, for an app's own account UI.
 *
 * It binds the resource into a Qwik store that a browser-only task subscribes to, so the server
 * render stays `loading`. Read the fields in the component's JSX and call `refresh` to read again.
 *
 * @param options - The optional parameters of the read.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 */
export function useMyPasskeys(options?: ZitadelResourceOptions["myPasskeys"]) {
  return useBindResource("useMyPasskeys", "myPasskeys", options);
}

/**
 * Reads the signed-in user's linked external identities, for an app's own account UI.
 *
 * It binds the resource into a Qwik store that a browser-only task subscribes to, so the server
 * render stays `loading`. Read the fields in the component's JSX and call `refresh` to read again.
 *
 * @param options - The optional parameters of the read.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 */
export function useMyIdentityLinks(options?: ZitadelResourceOptions["myIdentityLinks"]) {
  return useBindResource("useMyIdentityLinks", "myIdentityLinks", options);
}

/**
 * Reads the consents the signed-in user has given, for an app's own account UI.
 *
 * It binds the resource into a Qwik store that a browser-only task subscribes to, so the server
 * render stays `loading`. Read the fields in the component's JSX and call `refresh` to read again.
 *
 * @param options - The optional parameters of the read.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 */
export function useMyConsents(options?: ZitadelResourceOptions["myConsents"]) {
  return useBindResource("useMyConsents", "myConsents", options);
}

/**
 * Reads the state of the signed-in user's password, for an app's own account UI.
 *
 * It binds the resource into a Qwik store that a browser-only task subscribes to, so the server
 * render stays `loading`. Read the fields in the component's JSX and call `refresh` to read again.
 *
 * @param options - The optional parameters of the read.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 */
export function useMyPasswordState(options?: ZitadelResourceOptions["myPasswordState"]) {
  return useBindResource("useMyPasswordState", "myPasswordState", options);
}

/**
 * Reads the signed-in user's personal access tokens, for an app's own account UI.
 *
 * It binds the resource into a Qwik store that a browser-only task subscribes to, so the server
 * render stays `loading`. Read the fields in the component's JSX and call `refresh` to read again.
 *
 * @param options - The optional parameters of the read.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 */
export function useMyAccessTokens(options?: ZitadelResourceOptions["myAccessTokens"]) {
  return useBindResource("useMyAccessTokens", "myAccessTokens", options);
}

/**
 * Reads the teams the signed-in user belongs to, for an app's own account UI.
 *
 * It binds the resource into a Qwik store that a browser-only task subscribes to, so the server
 * render stays `loading`. Read the fields in the component's JSX and call `refresh` to read again.
 *
 * @param options - The optional parameters of the read.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 */
export function useMyTeams(options?: ZitadelResourceOptions["myTeams"]) {
  return useBindResource("useMyTeams", "myTeams", options);
}

/**
 * Reads the projects the signed-in user can reach, for an app's own account UI.
 *
 * It binds the resource into a Qwik store that a browser-only task subscribes to, so the server
 * render stays `loading`. Read the fields in the component's JSX and call `refresh` to read again.
 *
 * @param options - The optional parameters of the read.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 */
export function useMyProjects(options?: ZitadelResourceOptions["myProjects"]) {
  return useBindResource("useMyProjects", "myProjects", options);
}
