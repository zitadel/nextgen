import type { RequestEvent } from "@sveltejs/kit";

import { createMe, type ZitadelMe } from "@zitadel/sdk-core/me";

import { getAuth } from "./handle.js";

/**
 * Reads the signed-in user's own data inside a load function, endpoint or action.
 *
 * It is the server counterpart of the browser hooks such as `useMyProfile`: it answers `null` when
 * nobody is signed in, and otherwise an object with one method per read, which takes the same
 * options as its hook and resolves with the same data as that hook's `data`. It uses the session
 * that the hook from {@link createZitadelHandle} verified for this request, and reads from the
 * backend and for the project that hook judged it by, so it answers `null` wherever
 * {@link getAuth} answers signed out. A method rejects when the backend refuses the read or cannot
 * be reached. The answers can hold personal data, so return only the fields the page needs from a
 * load function.
 *
 * Naming: a server read is get<Resource>, and this one reads the signed-in user, so it is getMe. It
 * takes the framework's own request event, as {@link getAuth} does, and it is async because its
 * methods call the backend.
 *
 * @param event - The current SvelteKit request event.
 * @returns The signed-in user's reads, or `null` when nobody is signed in.
 *
 * @example
 * ```ts
 * import { redirect } from "@sveltejs/kit";
 * import { getMe } from "@zitadel/sdk-sveltekit/server";
 *
 * export const load = async (event) => {
 *   const me = await getMe(event);
 *   if (me === null) {
 *     throw redirect(302, "/login");
 *   }
 *   const profile = await me.profile();
 *   return { display: profile.display };
 * };
 * ```
 */
export async function getMe(event: RequestEvent): Promise<ZitadelMe | null> {
  return createMe(getAuth(event), event.locals.zitadelConnection);
}
