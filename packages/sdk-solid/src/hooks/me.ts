import { bindableResource, selfStores } from "@zitadel/sdk-core/session";

import { bindResource } from "./bind-resource.js";

/**
 * Reads the signed-in user's profile, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param params - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function useMyProfile(params?: Parameters<typeof selfStores.getMyUser>[0]) {
  return bindResource("useMyProfile", bindableResource(selfStores.getMyUser(params)));
}

/**
 * Reads the schema that describes the signed-in user's fields, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param params - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function useMyUserSchema(params?: Parameters<typeof selfStores.getMyUserSchema>[0]) {
  return bindResource("useMyUserSchema", bindableResource(selfStores.getMyUserSchema(params)));
}

/**
 * Reads the details of the current session, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param params - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function useMySessionDetails(params?: Parameters<typeof selfStores.getMySession>[0]) {
  return bindResource("useMySessionDetails", bindableResource(selfStores.getMySession(params)));
}

/**
 * Reads the signed-in user's sessions, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param params - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function useMySessions(params?: Parameters<typeof selfStores.listMySessions>[0]) {
  return bindResource("useMySessions", bindableResource(selfStores.listMySessions(params)));
}

/**
 * Reads the signed-in user's passkeys, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param params - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function useMyPasskeys(params?: Parameters<typeof selfStores.listMyPasskeys>[0]) {
  return bindResource("useMyPasskeys", bindableResource(selfStores.listMyPasskeys(params)));
}

/**
 * Reads the identity provider links of the signed-in user, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param params - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function useMyIdentityLinks(
  params?: Parameters<typeof selfStores.listMyIdentityLinks>[0],
) {
  return bindResource(
    "useMyIdentityLinks",
    bindableResource(selfStores.listMyIdentityLinks(params)),
  );
}

/**
 * Reads the consents the signed-in user has given, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param params - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function useMyConsents(params?: Parameters<typeof selfStores.listMyConsents>[0]) {
  return bindResource("useMyConsents", bindableResource(selfStores.listMyConsents(params)));
}

/**
 * Reads the state of the signed-in user's password, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param params - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function useMyPasswordState(
  params?: Parameters<typeof selfStores.getMyPasswordState>[0],
) {
  return bindResource(
    "useMyPasswordState",
    bindableResource(selfStores.getMyPasswordState(params)),
  );
}

/**
 * Reads the signed-in user's personal access tokens, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param params - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function useMyAccessTokens(
  params?: Parameters<typeof selfStores.listMyPersonalAccessTokens>[0],
) {
  return bindResource(
    "useMyAccessTokens",
    bindableResource(selfStores.listMyPersonalAccessTokens(params)),
  );
}

/**
 * Reads the teams the signed-in user belongs to, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param params - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function useMyTeams(params?: Parameters<typeof selfStores.listMyTeams>[0]) {
  return bindResource("useMyTeams", bindableResource(selfStores.listMyTeams(params)));
}

/**
 * Reads the projects the signed-in user can reach, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param params - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function useMyProjects(params?: Parameters<typeof selfStores.listMyProjects>[0]) {
  return bindResource("useMyProjects", bindableResource(selfStores.listMyProjects(params)));
}
