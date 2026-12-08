import type { ZitadelServerConnection } from "@zitadel/sdk-core/middleware";

import { createMe, type ZitadelMe } from "@zitadel/sdk-core/me";

import { CONNECTION_SHARED_MAP_KEY, getAuth } from "./request-handler.js";

/**
 * Reads the signed-in user's own data in a `routeLoader$`, a `routeAction$` or an endpoint.
 *
 * It is the server counterpart of the browser hooks such as `useMyProfile`: it answers `null` when
 * nobody is signed in, and otherwise an object with one method per read, which takes the same
 * options as its hook and resolves with the same data as that hook's `data`. It uses the session
 * that the handler from {@link createZitadelOnRequest} verified earlier in the same request, and
 * reads from the backend and for the project that handler judged it by, so it answers `null`
 * wherever {@link getAuth} answers signed out. A method rejects when the backend refuses the read
 * or cannot be reached. The answers can hold personal data, so return only the fields the page
 * needs from a loader.
 *
 * Naming: a server read is get<Resource>, and this one reads the signed-in user, so it is getMe. It
 * takes the framework's own request event, as {@link getAuth} does, and it is async because its
 * methods call the backend.
 *
 * @param ev - The current Qwik Router request event, or any object with a `sharedMap`.
 * @returns The signed-in user's reads, or `null` when nobody is signed in.
 *
 * @example
 * ```ts
 * import { routeLoader$ } from "@qwik.dev/router";
 * import { getMe } from "@zitadel/sdk-qwik-router/server";
 *
 * export const useDisplayName = routeLoader$(async (ev) => {
 *   const me = await getMe(ev);
 *   if (me === null) {
 *     throw ev.redirect(302, "/login");
 *   }
 *   const profile = await me.profile();
 *   return profile.display;
 * });
 * ```
 */
export async function getMe(ev: { sharedMap: Map<string, unknown> }): Promise<ZitadelMe | null> {
  return createMe(
    getAuth(ev),
    ev.sharedMap.get(CONNECTION_SHARED_MAP_KEY) as ZitadelServerConnection | undefined,
  );
}
