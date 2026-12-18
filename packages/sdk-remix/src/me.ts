import type { RequestContext } from "remix/router";

import { createMe, type ZitadelMe } from "@zitadel/sdk-core/me";

import { getAuth, getConnection } from "./middleware.js";

/**
 * Reads the signed-in user's own data inside a page, endpoint or action.
 *
 * It is the server counterpart of the browser hooks such as `useMyProfile` in the other SDKs: it
 * answers `null` when nobody is signed in, and otherwise an object with one method per read,
 * which takes the same options as its hook and resolves with the same data as that hook's `data`.
 * It uses the session that the middleware from {@link createZitadelMiddleware} verified for this
 * request, and reads from the backend and for the project that the middleware judged it by, so it
 * answers `null` wherever {@link getAuth} answers signed out. A method rejects when the backend
 * refuses the read or cannot be reached. The answers can hold personal data, so pass only the
 * fields a page needs to a client island.
 *
 * Naming: a server read is get<Resource>, and this one reads the signed-in user, so it is getMe.
 * It takes the framework's own request context, as {@link getAuth} does, and it is async because
 * its methods call the backend.
 *
 * @param context - The current Remix request context, such as the context an action receives.
 * @returns The signed-in user's reads, or `null` when nobody is signed in.
 *
 * @example
 * ```ts
 * import { getMe } from "@zitadel/sdk-remix/server";
 *
 * export async function profile(context) {
 *   const me = await getMe(context);
 *   if (me === null) {
 *     return new Response(null, { status: 302, headers: { location: "/login" } });
 *   }
 *   const profile = await me.profile();
 *   return new Response(profile.id);
 * }
 * ```
 */
export async function getMe(context: Pick<RequestContext, "get">): Promise<ZitadelMe | null> {
  return createMe(getAuth(context), getConnection(context));
}
