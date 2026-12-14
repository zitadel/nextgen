import type { ZitadelResourceOptions } from "@zitadel/sdk-core/session";

import { useBindResource } from "./bind-resource.js";

/**
 * Reads the signed-in user's own profile for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `getMyUser` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as fields of a Qwik store, and `refresh`.
 */
export function useMyProfile(options?: ZitadelResourceOptions["myProfile"]) {
  return useBindResource("useMyProfile", "myProfile", options);
}

/**
 * Reads the schema that describes the signed-in user's profile fields for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `getMyUserSchema` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as fields of a Qwik store, and `refresh`.
 */
export function useMyUserSchema(options?: ZitadelResourceOptions["myUserSchema"]) {
  return useBindResource("useMyUserSchema", "myUserSchema", options);
}

/**
 * Reads the details of the current session for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `getMySession` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as fields of a Qwik store, and `refresh`.
 */
export function useMySessionDetails(options?: ZitadelResourceOptions["mySessionDetails"]) {
  return useBindResource("useMySessionDetails", "mySessionDetails", options);
}

/**
 * Reads the signed-in user's sessions for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `listMySessions` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as fields of a Qwik store, and `refresh`.
 */
export function useMySessions(options?: ZitadelResourceOptions["mySessions"]) {
  return useBindResource("useMySessions", "mySessions", options);
}

/**
 * Reads the signed-in user's registered passkeys for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `listMyPasskeys` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as fields of a Qwik store, and `refresh`.
 */
export function useMyPasskeys(options?: ZitadelResourceOptions["myPasskeys"]) {
  return useBindResource("useMyPasskeys", "myPasskeys", options);
}

/**
 * Reads the external identities linked to the signed-in user for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `listMyIdentityLinks` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as fields of a Qwik store, and `refresh`.
 */
export function useMyIdentityLinks(options?: ZitadelResourceOptions["myIdentityLinks"]) {
  return useBindResource("useMyIdentityLinks", "myIdentityLinks", options);
}

/**
 * Reads the consents the signed-in user has granted for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `listMyConsents` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as fields of a Qwik store, and `refresh`.
 */
export function useMyConsents(options?: ZitadelResourceOptions["myConsents"]) {
  return useBindResource("useMyConsents", "myConsents", options);
}

/**
 * Reads whether the signed-in user has a password and its state for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `getMyPasswordState` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as fields of a Qwik store, and `refresh`.
 */
export function useMyPasswordState(options?: ZitadelResourceOptions["myPasswordState"]) {
  return useBindResource("useMyPasswordState", "myPasswordState", options);
}

/**
 * Reads the signed-in user's personal access tokens for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `listMyPersonalAccessTokens` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as fields of a Qwik store, and `refresh`.
 */
export function useMyAccessTokens(options?: ZitadelResourceOptions["myAccessTokens"]) {
  return useBindResource("useMyAccessTokens", "myAccessTokens", options);
}

/**
 * Reads the teams the signed-in user belongs to for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `listMyTeams` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as fields of a Qwik store, and `refresh`.
 */
export function useMyTeams(options?: ZitadelResourceOptions["myTeams"]) {
  return useBindResource("useMyTeams", "myTeams", options);
}

/**
 * Reads the projects the signed-in user can access for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `listMyProjects` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as fields of a Qwik store, and `refresh`.
 */
export function useMyProjects(options?: ZitadelResourceOptions["myProjects"]) {
  return useBindResource("useMyProjects", "myProjects", options);
}
