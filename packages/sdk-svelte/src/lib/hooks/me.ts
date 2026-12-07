import { bindableResource, selfStores } from "@zitadel/sdk-core/session";

import { bindResource } from "./bind-resource.js";

/**
 * Reads the signed-in user's own profile, for an app's own UI. The store reads the project that `configureZitadel()` set up.
 *
 * Inside a component the readable starts at `loading`, the value the server rendered, and takes the
 * store's answer one microtask later, so the page hydrates.
 *
 * @param params - The optional parameters of the read.
 * @returns A readable of the result, with `refresh`.
 */
export function zitadelProfile(params?: Parameters<typeof selfStores.getMyUser>[0]) {
  return bindResource("zitadelProfile", bindableResource(selfStores.getMyUser(params)));
}

/**
 * Reads the schema of the signed-in user's own profile, for an app's own UI. The store reads the project that `configureZitadel()` set up.
 *
 * Inside a component the readable starts at `loading`, the value the server rendered, and takes the
 * store's answer one microtask later, so the page hydrates.
 *
 * @param params - The optional parameters of the read.
 * @returns A readable of the result, with `refresh`.
 */
export function zitadelUserSchema(params?: Parameters<typeof selfStores.getMyUserSchema>[0]) {
  return bindResource("zitadelUserSchema", bindableResource(selfStores.getMyUserSchema(params)));
}

/**
 * Reads the details of the current session, for an app's own UI. The store reads the project that `configureZitadel()` set up.
 *
 * Inside a component the readable starts at `loading`, the value the server rendered, and takes the
 * store's answer one microtask later, so the page hydrates.
 *
 * @param params - The optional parameters of the read.
 * @returns A readable of the result, with `refresh`.
 */
export function zitadelSessionDetails(params?: Parameters<typeof selfStores.getMySession>[0]) {
  return bindResource("zitadelSessionDetails", bindableResource(selfStores.getMySession(params)));
}

/**
 * Reads the signed-in user's sessions, for an app's own UI. The store reads the project that `configureZitadel()` set up.
 *
 * Inside a component the readable starts at `loading`, the value the server rendered, and takes the
 * store's answer one microtask later, so the page hydrates.
 *
 * @param params - The optional parameters of the read.
 * @returns A readable of the result, with `refresh`.
 */
export function zitadelSessions(params?: Parameters<typeof selfStores.listMySessions>[0]) {
  return bindResource("zitadelSessions", bindableResource(selfStores.listMySessions(params)));
}

/**
 * Reads the signed-in user's passkeys, for an app's own UI. The store reads the project that `configureZitadel()` set up.
 *
 * Inside a component the readable starts at `loading`, the value the server rendered, and takes the
 * store's answer one microtask later, so the page hydrates.
 *
 * @param params - The optional parameters of the read.
 * @returns A readable of the result, with `refresh`.
 */
export function zitadelPasskeys(params?: Parameters<typeof selfStores.listMyPasskeys>[0]) {
  return bindResource("zitadelPasskeys", bindableResource(selfStores.listMyPasskeys(params)));
}

/**
 * Reads the identity provider links on the signed-in user's account, for an app's own UI. The store reads the project that `configureZitadel()` set up.
 *
 * Inside a component the readable starts at `loading`, the value the server rendered, and takes the
 * store's answer one microtask later, so the page hydrates.
 *
 * @param params - The optional parameters of the read.
 * @returns A readable of the result, with `refresh`.
 */
export function zitadelIdentityLinks(
  params?: Parameters<typeof selfStores.listMyIdentityLinks>[0],
) {
  return bindResource(
    "zitadelIdentityLinks",
    bindableResource(selfStores.listMyIdentityLinks(params)),
  );
}

/**
 * Reads the consents the signed-in user has granted, for an app's own UI. The store reads the project that `configureZitadel()` set up.
 *
 * Inside a component the readable starts at `loading`, the value the server rendered, and takes the
 * store's answer one microtask later, so the page hydrates.
 *
 * @param params - The optional parameters of the read.
 * @returns A readable of the result, with `refresh`.
 */
export function zitadelConsents(params?: Parameters<typeof selfStores.listMyConsents>[0]) {
  return bindResource("zitadelConsents", bindableResource(selfStores.listMyConsents(params)));
}

/**
 * Reads whether and how the signed-in user's password is set, for an app's own UI. The store reads the project that `configureZitadel()` set up.
 *
 * Inside a component the readable starts at `loading`, the value the server rendered, and takes the
 * store's answer one microtask later, so the page hydrates.
 *
 * @param params - The optional parameters of the read.
 * @returns A readable of the result, with `refresh`.
 */
export function zitadelPasswordState(params?: Parameters<typeof selfStores.getMyPasswordState>[0]) {
  return bindResource(
    "zitadelPasswordState",
    bindableResource(selfStores.getMyPasswordState(params)),
  );
}

/**
 * Reads the signed-in user's personal access tokens, for an app's own UI. The store reads the project that `configureZitadel()` set up.
 *
 * Inside a component the readable starts at `loading`, the value the server rendered, and takes the
 * store's answer one microtask later, so the page hydrates.
 *
 * @param params - The optional parameters of the read.
 * @returns A readable of the result, with `refresh`.
 */
export function zitadelAccessTokens(
  params?: Parameters<typeof selfStores.listMyPersonalAccessTokens>[0],
) {
  return bindResource(
    "zitadelAccessTokens",
    bindableResource(selfStores.listMyPersonalAccessTokens(params)),
  );
}

/**
 * Reads the teams the signed-in user belongs to, for an app's own UI. The store reads the project that `configureZitadel()` set up.
 *
 * Inside a component the readable starts at `loading`, the value the server rendered, and takes the
 * store's answer one microtask later, so the page hydrates.
 *
 * @param params - The optional parameters of the read.
 * @returns A readable of the result, with `refresh`.
 */
export function zitadelTeams(params?: Parameters<typeof selfStores.listMyTeams>[0]) {
  return bindResource("zitadelTeams", bindableResource(selfStores.listMyTeams(params)));
}

/**
 * Reads the projects the signed-in user can reach, for an app's own UI. The store reads the project that `configureZitadel()` set up.
 *
 * Inside a component the readable starts at `loading`, the value the server rendered, and takes the
 * store's answer one microtask later, so the page hydrates.
 *
 * @param params - The optional parameters of the read.
 * @returns A readable of the result, with `refresh`.
 */
export function zitadelProjects(params?: Parameters<typeof selfStores.listMyProjects>[0]) {
  return bindResource("zitadelProjects", bindableResource(selfStores.listMyProjects(params)));
}
