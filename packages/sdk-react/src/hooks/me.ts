import { bindableResource, selfStores } from "@zitadel/sdk-core/session";

import { useBindResource } from "./bind-resource.js";

/**
 * Reads the signed-in user's own profile for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * `selfStores.getMyUser` from `@zitadel/sdk-core`. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param params - Optional parameters of the read.
 * @returns The snapshot of the read and a refresh function, in the form the framework reads.
 */
export function useMyProfile(params?: Parameters<typeof selfStores.getMyUser>[0]) {
  return useBindResource("useMyProfile", bindableResource(selfStores.getMyUser(params)));
}

/**
 * Reads the schema that describes the signed-in user's profile fields for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * `selfStores.getMyUserSchema` from `@zitadel/sdk-core`. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param params - Optional parameters of the read.
 * @returns The snapshot of the read and a refresh function, in the form the framework reads.
 */
export function useMyUserSchema(params?: Parameters<typeof selfStores.getMyUserSchema>[0]) {
  return useBindResource("useMyUserSchema", bindableResource(selfStores.getMyUserSchema(params)));
}

/**
 * Reads the details of the current session for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * `selfStores.getMySession` from `@zitadel/sdk-core`. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param params - Optional parameters of the read.
 * @returns The snapshot of the read and a refresh function, in the form the framework reads.
 */
export function useMySessionDetails(params?: Parameters<typeof selfStores.getMySession>[0]) {
  return useBindResource("useMySessionDetails", bindableResource(selfStores.getMySession(params)));
}

/**
 * Reads the signed-in user's sessions for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * `selfStores.listMySessions` from `@zitadel/sdk-core`. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param params - Optional parameters of the read.
 * @returns The snapshot of the read and a refresh function, in the form the framework reads.
 */
export function useMySessions(params?: Parameters<typeof selfStores.listMySessions>[0]) {
  return useBindResource("useMySessions", bindableResource(selfStores.listMySessions(params)));
}

/**
 * Reads the signed-in user's registered passkeys for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * `selfStores.listMyPasskeys` from `@zitadel/sdk-core`. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param params - Optional parameters of the read.
 * @returns The snapshot of the read and a refresh function, in the form the framework reads.
 */
export function useMyPasskeys(params?: Parameters<typeof selfStores.listMyPasskeys>[0]) {
  return useBindResource("useMyPasskeys", bindableResource(selfStores.listMyPasskeys(params)));
}

/**
 * Reads the external identities linked to the signed-in user for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * `selfStores.listMyIdentityLinks` from `@zitadel/sdk-core`. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param params - Optional parameters of the read.
 * @returns The snapshot of the read and a refresh function, in the form the framework reads.
 */
export function useMyIdentityLinks(params?: Parameters<typeof selfStores.listMyIdentityLinks>[0]) {
  return useBindResource(
    "useMyIdentityLinks",
    bindableResource(selfStores.listMyIdentityLinks(params)),
  );
}

/**
 * Reads the consents the signed-in user has granted for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * `selfStores.listMyConsents` from `@zitadel/sdk-core`. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param params - Optional parameters of the read.
 * @returns The snapshot of the read and a refresh function, in the form the framework reads.
 */
export function useMyConsents(params?: Parameters<typeof selfStores.listMyConsents>[0]) {
  return useBindResource("useMyConsents", bindableResource(selfStores.listMyConsents(params)));
}

/**
 * Reads whether the signed-in user has a password and its state for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * `selfStores.getMyPasswordState` from `@zitadel/sdk-core`. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param params - Optional parameters of the read.
 * @returns The snapshot of the read and a refresh function, in the form the framework reads.
 */
export function useMyPasswordState(params?: Parameters<typeof selfStores.getMyPasswordState>[0]) {
  return useBindResource(
    "useMyPasswordState",
    bindableResource(selfStores.getMyPasswordState(params)),
  );
}

/**
 * Reads the signed-in user's personal access tokens for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * `selfStores.listMyPersonalAccessTokens` from `@zitadel/sdk-core`. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param params - Optional parameters of the read.
 * @returns The snapshot of the read and a refresh function, in the form the framework reads.
 */
export function useMyAccessTokens(
  params?: Parameters<typeof selfStores.listMyPersonalAccessTokens>[0],
) {
  return useBindResource(
    "useMyAccessTokens",
    bindableResource(selfStores.listMyPersonalAccessTokens(params)),
  );
}

/**
 * Reads the teams the signed-in user belongs to for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * `selfStores.listMyTeams` from `@zitadel/sdk-core`. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param params - Optional parameters of the read.
 * @returns The snapshot of the read and a refresh function, in the form the framework reads.
 */
export function useMyTeams(params?: Parameters<typeof selfStores.listMyTeams>[0]) {
  return useBindResource("useMyTeams", bindableResource(selfStores.listMyTeams(params)));
}

/**
 * Reads the projects the signed-in user can access for an app's own UI.
 *
 * Use it in an account page or menu that shows this data. It binds the framework's reactivity to
 * `selfStores.listMyProjects` from `@zitadel/sdk-core`. The first component that uses it asks the server, and every
 * component on the page shares that one read, so several components cause one request.
 *
 * @param params - Optional parameters of the read.
 * @returns The snapshot of the read and a refresh function, in the form the framework reads.
 */
export function useMyProjects(params?: Parameters<typeof selfStores.listMyProjects>[0]) {
  return useBindResource("useMyProjects", bindableResource(selfStores.listMyProjects(params)));
}
