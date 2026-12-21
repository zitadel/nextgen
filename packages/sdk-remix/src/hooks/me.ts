import type { ZitadelResourceOptions } from "@zitadel/sdk-core/session";

import { bindResource } from "./bind-resource.js";
import type { ZitadelRemixHandle } from "./types.js";

/**
 * Reads the signed-in user's own profile for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `getMyUser` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param handle - The component's handle, which the component receives as its first argument.
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as reactive getters, and `refresh`. It also
 * returns the action `update`, which saves the profile fields. A successful `update` reads the data
 * again.
 */
export function useMyProfile(
  handle: ZitadelRemixHandle,
  options?: ZitadelResourceOptions["myProfile"],
) {
  return bindResource(handle, "useMyProfile", "myProfile", options);
}

/**
 * Reads the schema that describes the signed-in user's profile fields for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `getMyUserSchema` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param handle - The component's handle, which the component receives as its first argument.
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as reactive getters, and `refresh`.
 */
export function useMyUserSchema(
  handle: ZitadelRemixHandle,
  options?: ZitadelResourceOptions["myUserSchema"],
) {
  return bindResource(handle, "useMyUserSchema", "myUserSchema", options);
}

/**
 * Reads the details of the current session for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `getMySession` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param handle - The component's handle, which the component receives as its first argument.
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as reactive getters, and `refresh`.
 */
export function useMySessionDetails(
  handle: ZitadelRemixHandle,
  options?: ZitadelResourceOptions["mySessionDetails"],
) {
  return bindResource(handle, "useMySessionDetails", "mySessionDetails", options);
}

/**
 * Reads the signed-in user's sessions for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `listMySessions` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param handle - The component's handle, which the component receives as its first argument.
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as reactive getters, and `refresh`. It also
 * returns the action `signOut`, which ends one session by its id. A successful `signOut` reads the
 * data again.
 */
export function useMySessions(
  handle: ZitadelRemixHandle,
  options?: ZitadelResourceOptions["mySessions"],
) {
  return bindResource(handle, "useMySessions", "mySessions", options);
}

/**
 * Reads the signed-in user's registered passkeys for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `listMyPasskeys` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param handle - The component's handle, which the component receives as its first argument.
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as reactive getters, and `refresh`. It also
 * returns the actions `rename` and `remove`. A successful action reads the data again.
 */
export function useMyPasskeys(
  handle: ZitadelRemixHandle,
  options?: ZitadelResourceOptions["myPasskeys"],
) {
  return bindResource(handle, "useMyPasskeys", "myPasskeys", options);
}

/**
 * Reads the external identities linked to the signed-in user for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `listMyIdentityLinks` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param handle - The component's handle, which the component receives as its first argument.
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as reactive getters, and `refresh`.
 */
export function useMyIdentityLinks(
  handle: ZitadelRemixHandle,
  options?: ZitadelResourceOptions["myIdentityLinks"],
) {
  return bindResource(handle, "useMyIdentityLinks", "myIdentityLinks", options);
}

/**
 * Reads the consents the signed-in user has granted for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `listMyConsents` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param handle - The component's handle, which the component receives as its first argument.
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as reactive getters, and `refresh`. It also
 * returns the action `remove`, which revokes one consent by its id. A successful `remove` reads the
 * data again.
 */
export function useMyConsents(
  handle: ZitadelRemixHandle,
  options?: ZitadelResourceOptions["myConsents"],
) {
  return bindResource(handle, "useMyConsents", "myConsents", options);
}

/**
 * Reads whether the signed-in user has a password and its state for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `getMyPasswordState` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param handle - The component's handle, which the component receives as its first argument.
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as reactive getters, and `refresh`.
 */
export function useMyPasswordState(
  handle: ZitadelRemixHandle,
  options?: ZitadelResourceOptions["myPasswordState"],
) {
  return bindResource(handle, "useMyPasswordState", "myPasswordState", options);
}

/**
 * Reads the signed-in user's personal access tokens for an app's own UI.
 *
 * Only a person of the platform project has personal access tokens, and only when the server turns them
 * on. For anyone else the status is `error`, and `remove()` cannot succeed.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `listMyPersonalAccessTokens` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param handle - The component's handle, which the component receives as its first argument.
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as reactive getters, and `refresh`. It also
 * returns the action `remove`, which revokes one personal access token by its id. A successful
 * `remove` reads the data again.
 */
export function useMyAccessTokens(
  handle: ZitadelRemixHandle,
  options?: ZitadelResourceOptions["myAccessTokens"],
) {
  return bindResource(handle, "useMyAccessTokens", "myAccessTokens", options);
}

/**
 * Reads the teams the signed-in user belongs to for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `listMyTeams` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param handle - The component's handle, which the component receives as its first argument.
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as reactive getters, and `refresh`.
 */
export function useMyTeams(
  handle: ZitadelRemixHandle,
  options?: ZitadelResourceOptions["myTeams"],
) {
  return bindResource(handle, "useMyTeams", "myTeams", options);
}
