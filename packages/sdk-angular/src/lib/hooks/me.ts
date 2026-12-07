import { bindableResource, selfStores } from "@zitadel/sdk-core/session";
import { bindResource } from "./bind-resource.js";

/**
 * Reads the signed-in user's own profile.
 *
 * It must run in an injection context. Each field of the result is a signal, and `refresh` reads
 * it again.
 *
 * @param params - Optional request parameters, passed to the read.
 * @returns The read's snapshot as signals, and `refresh`.
 */
export function injectMyProfile(params?: Parameters<typeof selfStores.getMyUser>[0]) {
  return bindResource("injectMyProfile", bindableResource(selfStores.getMyUser(params)));
}

/**
 * Reads the schema that describes the signed-in user's profile.
 *
 * It must run in an injection context. Each field of the result is a signal, and `refresh` reads
 * it again.
 *
 * @param params - Optional request parameters, passed to the read.
 * @returns The read's snapshot as signals, and `refresh`.
 */
export function injectMyUserSchema(params?: Parameters<typeof selfStores.getMyUserSchema>[0]) {
  return bindResource("injectMyUserSchema", bindableResource(selfStores.getMyUserSchema(params)));
}

/**
 * Reads the details of the current session.
 *
 * It must run in an injection context. Each field of the result is a signal, and `refresh` reads
 * it again.
 *
 * @param params - Optional request parameters, passed to the read.
 * @returns The read's snapshot as signals, and `refresh`.
 */
export function injectMySessionDetails(params?: Parameters<typeof selfStores.getMySession>[0]) {
  return bindResource("injectMySessionDetails", bindableResource(selfStores.getMySession(params)));
}

/**
 * Lists the signed-in user's sessions.
 *
 * It must run in an injection context. Each field of the result is a signal, and `refresh` reads
 * it again.
 *
 * @param params - Optional request parameters, passed to the read.
 * @returns The read's snapshot as signals, and `refresh`.
 */
export function injectMySessions(params?: Parameters<typeof selfStores.listMySessions>[0]) {
  return bindResource("injectMySessions", bindableResource(selfStores.listMySessions(params)));
}

/**
 * Lists the signed-in user's passkeys.
 *
 * It must run in an injection context. Each field of the result is a signal, and `refresh` reads
 * it again.
 *
 * @param params - Optional request parameters, passed to the read.
 * @returns The read's snapshot as signals, and `refresh`.
 */
export function injectMyPasskeys(params?: Parameters<typeof selfStores.listMyPasskeys>[0]) {
  return bindResource("injectMyPasskeys", bindableResource(selfStores.listMyPasskeys(params)));
}

/**
 * Lists the identity provider links of the signed-in user.
 *
 * It must run in an injection context. Each field of the result is a signal, and `refresh` reads
 * it again.
 *
 * @param params - Optional request parameters, passed to the read.
 * @returns The read's snapshot as signals, and `refresh`.
 */
export function injectMyIdentityLinks(
  params?: Parameters<typeof selfStores.listMyIdentityLinks>[0],
) {
  return bindResource(
    "injectMyIdentityLinks",
    bindableResource(selfStores.listMyIdentityLinks(params)),
  );
}

/**
 * Lists the consents the signed-in user has given.
 *
 * It must run in an injection context. Each field of the result is a signal, and `refresh` reads
 * it again.
 *
 * @param params - Optional request parameters, passed to the read.
 * @returns The read's snapshot as signals, and `refresh`.
 */
export function injectMyConsents(params?: Parameters<typeof selfStores.listMyConsents>[0]) {
  return bindResource("injectMyConsents", bindableResource(selfStores.listMyConsents(params)));
}

/**
 * Reads the state of the signed-in user's password.
 *
 * It must run in an injection context. Each field of the result is a signal, and `refresh` reads
 * it again.
 *
 * @param params - Optional request parameters, passed to the read.
 * @returns The read's snapshot as signals, and `refresh`.
 */
export function injectMyPasswordState(
  params?: Parameters<typeof selfStores.getMyPasswordState>[0],
) {
  return bindResource(
    "injectMyPasswordState",
    bindableResource(selfStores.getMyPasswordState(params)),
  );
}

/**
 * Lists the signed-in user's personal access tokens.
 *
 * It must run in an injection context. Each field of the result is a signal, and `refresh` reads
 * it again.
 *
 * @param params - Optional request parameters, passed to the read.
 * @returns The read's snapshot as signals, and `refresh`.
 */
export function injectMyAccessTokens(
  params?: Parameters<typeof selfStores.listMyPersonalAccessTokens>[0],
) {
  return bindResource(
    "injectMyAccessTokens",
    bindableResource(selfStores.listMyPersonalAccessTokens(params)),
  );
}

/**
 * Lists the teams the signed-in user belongs to.
 *
 * It must run in an injection context. Each field of the result is a signal, and `refresh` reads
 * it again.
 *
 * @param params - Optional request parameters, passed to the read.
 * @returns The read's snapshot as signals, and `refresh`.
 */
export function injectMyTeams(params?: Parameters<typeof selfStores.listMyTeams>[0]) {
  return bindResource("injectMyTeams", bindableResource(selfStores.listMyTeams(params)));
}

/**
 * Lists the projects the signed-in user can reach.
 *
 * It must run in an injection context. Each field of the result is a signal, and `refresh` reads
 * it again.
 *
 * @param params - Optional request parameters, passed to the read.
 * @returns The read's snapshot as signals, and `refresh`.
 */
export function injectMyProjects(params?: Parameters<typeof selfStores.listMyProjects>[0]) {
  return bindResource("injectMyProjects", bindableResource(selfStores.listMyProjects(params)));
}
