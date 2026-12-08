import type { H3Event } from "h3";

import { createMe, type ZitadelMe } from "@zitadel/sdk-core/me";

import { getAuth } from "./middleware";

/**
 * Reads the signed-in user's own data in a server route or API handler.
 *
 * It is the server counterpart of the browser hooks such as `useMyProfile`: it answers `null` when
 * nobody is signed in, and otherwise an object with one method per read, which takes the same
 * options as its hook and resolves with the same data as that hook's `data`. It uses the session
 * that the module's middleware verified for this request, and reads from the backend and for the
 * project that middleware judged it by, so it answers `null` wherever {@link getAuth} answers
 * signed out. A method rejects when the backend refuses the read or cannot be reached.
 *
 * Naming: a server read is get<Resource>, and this one reads the signed-in user, so it is getMe. It
 * takes the framework's own request event, as {@link getAuth} does, and it is async because its
 * methods call the backend.
 *
 * @param event - The current H3 event.
 * @returns The signed-in user's reads, or `null` when nobody is signed in.
 *
 * @example
 * ```ts
 * import { getMe } from "@zitadel/sdk-nuxt/server";
 *
 * export default defineEventHandler(async (event) => {
 *   const me = await getMe(event);
 *   if (me === null) {
 *     throw createError({ statusCode: 401 });
 *   }
 *   const profile = await me.profile();
 *   return { display: profile.display };
 * });
 * ```
 */
export async function getMe(event: H3Event): Promise<ZitadelMe | null> {
  return createMe(getAuth(event), event.context.zitadelConnection);
}
