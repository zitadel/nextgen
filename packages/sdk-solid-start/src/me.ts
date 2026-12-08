import { createMe, type ZitadelMe } from "@zitadel/sdk-core/me";

import { getAuth, type ZitadelSolidFetchEvent } from "./middleware.js";

/**
 * Reads the signed-in user's own data in a server function or route.
 *
 * It is the server counterpart of the browser hooks such as `useMyProfile`: it answers `null` when
 * nobody is signed in, and otherwise an object with one method per read, which takes the same
 * options as its hook and resolves with the same data as that hook's `data`. It uses the session
 * that the middleware from {@link createZitadelMiddleware} verified for this request, and reads from
 * the backend and for the project that middleware judged it by, so it answers `null` wherever
 * {@link getAuth} answers signed out. Inside a server function, obtain the event with
 * `getRequestEvent()` from `solid-js/web`. A method rejects when the backend refuses the read or
 * cannot be reached.
 *
 * Naming: a server read is get<Resource>, and this one reads the signed-in user, so it is getMe. It
 * takes the framework's own request event, as {@link getAuth} does, and it is async because its
 * methods call the backend.
 *
 * @param event - The current SolidStart request event.
 * @returns The signed-in user's reads, or `null` when nobody is signed in.
 *
 * @example
 * ```ts
 * import { getRequestEvent } from "solid-js/web";
 * import { getMe } from "@zitadel/sdk-solid-start/server";
 *
 * export async function loadDisplayName() {
 *   "use server";
 *   const me = await getMe(getRequestEvent()!);
 *   if (me === null) {
 *     throw new Error("Not signed in");
 *   }
 *   const profile = await me.profile();
 *   return profile.display;
 * }
 * ```
 */
export async function getMe(event: ZitadelSolidFetchEvent): Promise<ZitadelMe | null> {
  return createMe(getAuth(event), event.locals.zitadelConnection);
}
