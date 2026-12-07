import { bindableResource, selfStores } from "@zitadel/sdk-core/session";

import { bindResource } from "./bind-resource.js";

/**
 * Reads the signed-in user's profile, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param params - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function createMyProfile(params?: Parameters<typeof selfStores.getMyUser>[0]) {
  return bindResource("createMyProfile", bindableResource(selfStores.getMyUser(params)));
}

/**
 * Reads the schema that describes the signed-in user's fields, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param params - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function createMyUserSchema(params?: Parameters<typeof selfStores.getMyUserSchema>[0]) {
  return bindResource("createMyUserSchema", bindableResource(selfStores.getMyUserSchema(params)));
}

/**
 * Reads the details of the current session, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param params - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function createMySessionDetails(params?: Parameters<typeof selfStores.getMySession>[0]) {
  return bindResource("createMySessionDetails", bindableResource(selfStores.getMySession(params)));
}

/**
 * Reads the signed-in user's sessions, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param params - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function createMySessions(params?: Parameters<typeof selfStores.listMySessions>[0]) {
  return bindResource("createMySessions", bindableResource(selfStores.listMySessions(params)));
}

/**
 * Reads the signed-in user's passkeys, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param params - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function createMyPasskeys(params?: Parameters<typeof selfStores.listMyPasskeys>[0]) {
  return bindResource("createMyPasskeys", bindableResource(selfStores.listMyPasskeys(params)));
}

/**
 * Reads the identity provider links of the signed-in user, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param params - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function createMyIdentityLinks(
  params?: Parameters<typeof selfStores.listMyIdentityLinks>[0],
) {
  return bindResource(
    "createMyIdentityLinks",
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
export function createMyConsents(params?: Parameters<typeof selfStores.listMyConsents>[0]) {
  return bindResource("createMyConsents", bindableResource(selfStores.listMyConsents(params)));
}

/**
 * Reads the state of the signed-in user's password, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param params - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function createMyPasswordState(
  params?: Parameters<typeof selfStores.getMyPasswordState>[0],
) {
  return bindResource(
    "createMyPasswordState",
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
export function createMyAccessTokens(
  params?: Parameters<typeof selfStores.listMyPersonalAccessTokens>[0],
) {
  return bindResource(
    "createMyAccessTokens",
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
export function createMyTeams(params?: Parameters<typeof selfStores.listMyTeams>[0]) {
  return bindResource("createMyTeams", bindableResource(selfStores.listMyTeams(params)));
}

/**
 * Reads the projects the signed-in user can reach, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up.
 *
 * @param params - The read's optional parameters.
 * @returns The read's `status`, `data` and `error`, and `refresh`.
 */
export function createMyProjects(params?: Parameters<typeof selfStores.listMyProjects>[0]) {
  return bindResource("createMyProjects", bindableResource(selfStores.listMyProjects(params)));
}
