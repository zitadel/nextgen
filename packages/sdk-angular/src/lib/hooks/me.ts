import type { ZitadelResourceOptions } from "@zitadel/sdk-core/session";

import { bindResource } from "./bind-resource.js";

/**
 * Reads the signed-in user's own profile for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `getMyUser` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * It must run in an injection context.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as signals, and `refresh`. It also returns the
 * action `update(fields)`, which changes the signed-in user's attributes. A successful `update()`
 * reads the profile again, so every component that uses the hook shows the change.
 *
 * @example
 * ```ts
 * readonly profile = injectMyProfile();
 *
 * await this.profile.update({ name: "Ada Lovelace" });
 * ```
 */
export function injectMyProfile(options?: ZitadelResourceOptions["myProfile"]) {
  return bindResource("injectMyProfile", "myProfile", options);
}

/**
 * Reads the schema that describes the signed-in user's profile fields for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `getMyUserSchema` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * It must run in an injection context.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as signals, and `refresh`.
 */
export function injectMyUserSchema(options?: ZitadelResourceOptions["myUserSchema"]) {
  return bindResource("injectMyUserSchema", "myUserSchema", options);
}

/**
 * Reads the details of the current session for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `getMySession` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * It must run in an injection context.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as signals, and `refresh`.
 */
export function injectMySessionDetails(options?: ZitadelResourceOptions["mySessionDetails"]) {
  return bindResource("injectMySessionDetails", "mySessionDetails", options);
}

/**
 * Reads the signed-in user's sessions for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `listMySessions` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * It must run in an injection context.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as signals, and `refresh`. It also returns the
 * action `signOut(id)`, which ends one of the user's sessions. A successful `signOut()` reads the
 * sessions again, so every component that uses the hook shows the change.
 *
 * @example
 * ```ts
 * readonly sessions = injectMySessions();
 *
 * await this.sessions.signOut("session-id");
 * ```
 */
export function injectMySessions(options?: ZitadelResourceOptions["mySessions"]) {
  return bindResource("injectMySessions", "mySessions", options);
}

/**
 * Reads the signed-in user's registered passkeys for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `listMyPasskeys` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * It must run in an injection context.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as signals, and `refresh`. It also returns the
 * actions `rename(id, name)` and `remove(id, options?)`. Each successful action
 * reads the passkeys again, so every component that uses the hook shows the change.
 *
 * @example
 * ```ts
 * readonly passkeys = injectMyPasskeys();
 *
 * await this.passkeys.rename(passkey.id, "Work laptop");
 * ```
 */
export function injectMyPasskeys(options?: ZitadelResourceOptions["myPasskeys"]) {
  return bindResource("injectMyPasskeys", "myPasskeys", options);
}

/**
 * Reads the external identities linked to the signed-in user for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `listMyIdentityLinks` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * It must run in an injection context.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as signals, and `refresh`.
 */
export function injectMyIdentityLinks(options?: ZitadelResourceOptions["myIdentityLinks"]) {
  return bindResource("injectMyIdentityLinks", "myIdentityLinks", options);
}

/**
 * Reads the consents the signed-in user has granted for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `listMyConsents` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * It must run in an injection context.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as signals, and `refresh`. It also returns the
 * action `remove(id)`, which removes one consent. A successful `remove()` reads the consents
 * again, so every component that uses the hook shows the change.
 *
 * @example
 * ```ts
 * readonly consents = injectMyConsents();
 *
 * await this.consents.remove("consent-1");
 * ```
 */
export function injectMyConsents(options?: ZitadelResourceOptions["myConsents"]) {
  return bindResource("injectMyConsents", "myConsents", options);
}

/**
 * Reads whether the signed-in user has a password and its state for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `getMyPasswordState` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * It must run in an injection context.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as signals, and `refresh`.
 */
export function injectMyPasswordState(options?: ZitadelResourceOptions["myPasswordState"]) {
  return bindResource("injectMyPasswordState", "myPasswordState", options);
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
 * It must run in an injection context.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as signals, and `refresh`. It also returns the
 * action `remove(id)`, which removes one personal access token. A successful `remove()` reads the
 * tokens again, so every component that uses the hook shows the change.
 *
 * @example
 * ```ts
 * readonly tokens = injectMyAccessTokens();
 *
 * await this.tokens.remove("token-id");
 * ```
 */
export function injectMyAccessTokens(options?: ZitadelResourceOptions["myAccessTokens"]) {
  return bindResource("injectMyAccessTokens", "myAccessTokens", options);
}

/**
 * Reads the teams the signed-in user belongs to for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * the shared `listMyTeams` store. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * It must run in an injection context.
 *
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error` as signals, and `refresh`.
 */
export function injectMyTeams(options?: ZitadelResourceOptions["myTeams"]) {
  return bindResource("injectMyTeams", "myTeams", options);
}
