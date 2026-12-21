import type { ZitadelResourceOptions } from "@zitadel/sdk-core/session";

import { bindResource } from "./bind-resource.js";

/**
 * Reads the signed-in user's own profile for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `getMyUser` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as refs, and `refresh`. It also returns the
 * action `update(fields)`, which changes the signed-in user's attributes. A successful `update()`
 * reads the profile again, so every component that uses the hook shows the change.
 *
 * @example
 * ```ts
 * const { data, update } = useMyProfile();
 *
 * await update({ name: "Ada Lovelace" });
 * ```
 */
export function useMyProfile(options?: ZitadelResourceOptions["myProfile"]) {
  return bindResource("useMyProfile", "myProfile", options);
}

/**
 * Reads the schema that describes the signed-in user's profile fields for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `getMyUserSchema` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as refs, and `refresh`.
 */
export function useMyUserSchema(options?: ZitadelResourceOptions["myUserSchema"]) {
  return bindResource("useMyUserSchema", "myUserSchema", options);
}

/**
 * Reads the details of the current session for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `getMySession` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as refs, and `refresh`.
 */
export function useMySessionDetails(options?: ZitadelResourceOptions["mySessionDetails"]) {
  return bindResource("useMySessionDetails", "mySessionDetails", options);
}

/**
 * Reads the signed-in user's sessions for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `listMySessions` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as refs, and `refresh`. It also returns the
 * action `signOut(id)`, which ends one of the user's sessions. A successful `signOut()` reads the
 * sessions again, so every component that uses the hook shows the change.
 *
 * @example
 * ```ts
 * const { data, signOut } = useMySessions();
 *
 * await signOut("session-id");
 * ```
 */
export function useMySessions(options?: ZitadelResourceOptions["mySessions"]) {
  return bindResource("useMySessions", "mySessions", options);
}

/**
 * Reads the signed-in user's registered passkeys for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `listMyPasskeys` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as refs, and `refresh`. It also returns the
 * actions `rename(id, name)` and `remove(id, options?)`. Each successful action
 * reads the passkeys again, so every component that uses the hook shows the change.
 *
 * @example
 * ```ts
 * const { data, rename, remove } = useMyPasskeys();
 *
 * await rename(passkey.id, "Work laptop");
 * ```
 */
export function useMyPasskeys(options?: ZitadelResourceOptions["myPasskeys"]) {
  return bindResource("useMyPasskeys", "myPasskeys", options);
}

/**
 * Reads the external identities linked to the signed-in user for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `listMyIdentityLinks` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as refs, and `refresh`.
 */
export function useMyIdentityLinks(options?: ZitadelResourceOptions["myIdentityLinks"]) {
  return bindResource("useMyIdentityLinks", "myIdentityLinks", options);
}

/**
 * Reads the consents the signed-in user has granted for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `listMyConsents` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as refs, and `refresh`. It also returns the
 * action `remove(id)`, which removes one consent. A successful `remove()` reads the consents
 * again, so every component that uses the hook shows the change.
 *
 * @example
 * ```ts
 * const { data, remove } = useMyConsents();
 *
 * await remove(data.value?.consents[0]?.id ?? "");
 * ```
 */
export function useMyConsents(options?: ZitadelResourceOptions["myConsents"]) {
  return bindResource("useMyConsents", "myConsents", options);
}

/**
 * Reads whether the signed-in user has a password and its state for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `getMyPasswordState` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as refs, and `refresh`.
 */
export function useMyPasswordState(options?: ZitadelResourceOptions["myPasswordState"]) {
  return bindResource("useMyPasswordState", "myPasswordState", options);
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
 * @returns The read's `status`, `data` and `error` as refs, and `refresh`. It also returns the
 * action `remove(id)`, which removes one personal access token. A successful `remove()` reads the
 * tokens again, so every component that uses the hook shows the change.
 *
 * @example
 * ```ts
 * const { data, remove } = useMyAccessTokens();
 *
 * await remove("token-id");
 * ```
 */
export function useMyAccessTokens(options?: ZitadelResourceOptions["myAccessTokens"]) {
  return bindResource("useMyAccessTokens", "myAccessTokens", options);
}

/**
 * Reads the teams the signed-in user belongs to for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `listMyTeams` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as refs, and `refresh`.
 */
export function useMyTeams(options?: ZitadelResourceOptions["myTeams"]) {
  return bindResource("useMyTeams", "myTeams", options);
}
