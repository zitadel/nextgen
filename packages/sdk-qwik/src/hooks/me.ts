import { bindableResource, selfStores } from "@zitadel/sdk-core/session";

import { useBindResource } from "./bind-resource.js";

/**
 * Reads the signed-in user's own profile, for an app's own account UI.
 *
 * It binds the resource into a Qwik store that a browser-only task subscribes to, so the server
 * render stays `loading`. Read the fields in the component's JSX and call `refresh` to read again.
 *
 * @param params - The optional parameters of the read.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 */
export function useMyProfile(params?: Parameters<typeof selfStores.getMyUser>[0]) {
  return useBindResource("useMyProfile", bindableResource(selfStores.getMyUser(params)));
}

/**
 * Reads the schema that describes the signed-in user's profile, for an app's own account UI.
 *
 * It binds the resource into a Qwik store that a browser-only task subscribes to, so the server
 * render stays `loading`. Read the fields in the component's JSX and call `refresh` to read again.
 *
 * @param params - The optional parameters of the read.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 */
export function useMyUserSchema(params?: Parameters<typeof selfStores.getMyUserSchema>[0]) {
  return useBindResource("useMyUserSchema", bindableResource(selfStores.getMyUserSchema(params)));
}

/**
 * Reads the details of the signed-in user's current session, for an app's own account UI.
 *
 * It binds the resource into a Qwik store that a browser-only task subscribes to, so the server
 * render stays `loading`. Read the fields in the component's JSX and call `refresh` to read again.
 *
 * @param params - The optional parameters of the read.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 */
export function useMySessionDetails(params?: Parameters<typeof selfStores.getMySession>[0]) {
  return useBindResource("useMySessionDetails", bindableResource(selfStores.getMySession(params)));
}

/**
 * Reads the signed-in user's sessions, for an app's own account UI.
 *
 * It binds the resource into a Qwik store that a browser-only task subscribes to, so the server
 * render stays `loading`. Read the fields in the component's JSX and call `refresh` to read again.
 *
 * @param params - The optional parameters of the read.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 */
export function useMySessions(params?: Parameters<typeof selfStores.listMySessions>[0]) {
  return useBindResource("useMySessions", bindableResource(selfStores.listMySessions(params)));
}

/**
 * Reads the signed-in user's passkeys, for an app's own account UI.
 *
 * It binds the resource into a Qwik store that a browser-only task subscribes to, so the server
 * render stays `loading`. Read the fields in the component's JSX and call `refresh` to read again.
 *
 * @param params - The optional parameters of the read.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 */
export function useMyPasskeys(params?: Parameters<typeof selfStores.listMyPasskeys>[0]) {
  return useBindResource("useMyPasskeys", bindableResource(selfStores.listMyPasskeys(params)));
}

/**
 * Reads the signed-in user's linked external identities, for an app's own account UI.
 *
 * It binds the resource into a Qwik store that a browser-only task subscribes to, so the server
 * render stays `loading`. Read the fields in the component's JSX and call `refresh` to read again.
 *
 * @param params - The optional parameters of the read.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 */
export function useMyIdentityLinks(params?: Parameters<typeof selfStores.listMyIdentityLinks>[0]) {
  return useBindResource(
    "useMyIdentityLinks",
    bindableResource(selfStores.listMyIdentityLinks(params)),
  );
}

/**
 * Reads the consents the signed-in user has given, for an app's own account UI.
 *
 * It binds the resource into a Qwik store that a browser-only task subscribes to, so the server
 * render stays `loading`. Read the fields in the component's JSX and call `refresh` to read again.
 *
 * @param params - The optional parameters of the read.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 */
export function useMyConsents(params?: Parameters<typeof selfStores.listMyConsents>[0]) {
  return useBindResource("useMyConsents", bindableResource(selfStores.listMyConsents(params)));
}

/**
 * Reads the state of the signed-in user's password, for an app's own account UI.
 *
 * It binds the resource into a Qwik store that a browser-only task subscribes to, so the server
 * render stays `loading`. Read the fields in the component's JSX and call `refresh` to read again.
 *
 * @param params - The optional parameters of the read.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 */
export function useMyPasswordState(params?: Parameters<typeof selfStores.getMyPasswordState>[0]) {
  return useBindResource(
    "useMyPasswordState",
    bindableResource(selfStores.getMyPasswordState(params)),
  );
}

/**
 * Reads the signed-in user's personal access tokens, for an app's own account UI.
 *
 * It binds the resource into a Qwik store that a browser-only task subscribes to, so the server
 * render stays `loading`. Read the fields in the component's JSX and call `refresh` to read again.
 *
 * @param params - The optional parameters of the read.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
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
 * Reads the teams the signed-in user belongs to, for an app's own account UI.
 *
 * It binds the resource into a Qwik store that a browser-only task subscribes to, so the server
 * render stays `loading`. Read the fields in the component's JSX and call `refresh` to read again.
 *
 * @param params - The optional parameters of the read.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 */
export function useMyTeams(params?: Parameters<typeof selfStores.listMyTeams>[0]) {
  return useBindResource("useMyTeams", bindableResource(selfStores.listMyTeams(params)));
}

/**
 * Reads the projects the signed-in user can reach, for an app's own account UI.
 *
 * It binds the resource into a Qwik store that a browser-only task subscribes to, so the server
 * render stays `loading`. Read the fields in the component's JSX and call `refresh` to read again.
 *
 * @param params - The optional parameters of the read.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 */
export function useMyProjects(params?: Parameters<typeof selfStores.listMyProjects>[0]) {
  return useBindResource("useMyProjects", bindableResource(selfStores.listMyProjects(params)));
}
