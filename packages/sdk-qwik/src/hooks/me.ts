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
 * @returns The read's `status`, `data` and `error` as fields of a Qwik store, and `refresh`. It also returns the action `update`. A successful `update` reads the data again.
 *
 * @example
 * ```tsx
 * import { component$ } from "@qwik.dev/core";
 * import { useMyProfile } from "@zitadel/sdk-qwik";
 *
 * export const Account = component$(() => {
 *   const profile = useMyProfile();
 *   return <button onClick$={() => profile.update({ name: "Ada Lovelace" })}>Save</button>;
 * });
 * ```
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
 * @returns The read's `status`, `data` and `error` as fields of a Qwik store, and `refresh`. It also returns the action `signOut`. A successful `signOut` reads the data again.
 *
 * @example
 * ```tsx
 * import { component$ } from "@qwik.dev/core";
 * import { useMySessions } from "@zitadel/sdk-qwik";
 *
 * export const Account = component$(() => {
 *   const sessions = useMySessions();
 *   return <button onClick$={() => sessions.signOut(session.id)}>Sign out</button>;
 * });
 * ```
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
 * @returns The read's `status`, `data` and `error` as fields of a Qwik store, and `refresh`. It also returns the actions `rename` and `remove`. A successful action reads the data again.
 *
 * @example
 * ```tsx
 * import { component$ } from "@qwik.dev/core";
 * import { useMyPasskeys } from "@zitadel/sdk-qwik";
 *
 * export const Account = component$(() => {
 *   const passkeys = useMyPasskeys();
 *   return <button onClick$={() => passkeys.rename(passkey.id, "Work laptop")}>Rename</button>;
 * });
 * ```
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
 * @returns The read's `status`, `data` and `error` as fields of a Qwik store, and `refresh`. It also returns the action `remove`. A successful `remove` reads the data again.
 *
 * @example
 * ```tsx
 * import { component$ } from "@qwik.dev/core";
 * import { useMyConsents } from "@zitadel/sdk-qwik";
 *
 * export const Account = component$(() => {
 *   const consents = useMyConsents();
 *   return <button onClick$={() => consents.remove(consent.id)}>Revoke</button>;
 * });
 * ```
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
 * Only a person of the platform project has personal access tokens, and only when the server turns them
 * on. For anyone else the status is `error`, and `remove()` cannot succeed.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `listMyPersonalAccessTokens` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as fields of a Qwik store, and `refresh`. It also returns the action `remove`. A successful `remove` reads the data again.
 *
 * @example
 * ```tsx
 * import { component$ } from "@qwik.dev/core";
 * import { useMyAccessTokens } from "@zitadel/sdk-qwik";
 *
 * export const Account = component$(() => {
 *   const tokens = useMyAccessTokens();
 *   return <button onClick$={() => tokens.remove(token.id)}>Delete</button>;
 * });
 * ```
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
