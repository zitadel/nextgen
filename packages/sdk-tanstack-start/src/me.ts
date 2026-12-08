import type { ZitadelAuthResult, ZitadelServerConnection } from "@zitadel/sdk-core/middleware";

import { createMe, type ZitadelMe } from "@zitadel/sdk-core/me";

import { getAuth } from "./middleware.js";

/**
 * Reads the signed-in user's own data in a server function.
 *
 * It is the server counterpart of the browser hooks such as `useMyProfile`: it answers `null` when
 * nobody is signed in, and otherwise an object with one method per read, which takes the same
 * options as its hook and resolves with the same data as that hook's `data`. It uses the session
 * that {@link createZitadelRequestMiddleware} verified for this request, and reads from the backend
 * and for the project that middleware judged it by, so it answers `null` wherever {@link getAuth}
 * answers signed out, including on a client-side navigation where the context carries nothing. A
 * method rejects when the backend refuses the read or cannot be reached.
 *
 * Naming: a server read is get<Resource>, and this one reads the signed-in user, so it is getMe. It
 * takes the context a server function receives, as {@link getAuth} does, and it is async because
 * its methods call the backend.
 *
 * @param context - The context a server function handler receives, or `undefined`.
 * @returns The signed-in user's reads, or `null` when nobody is signed in.
 *
 * @example
 * ```ts
 * import { createServerFn } from "@tanstack/react-start";
 * import { getMe } from "@zitadel/sdk-tanstack-start/server";
 *
 * export const getDisplayName = createServerFn().handler(async ({ context }) => {
 *   const me = await getMe(context);
 *   if (me === null) {
 *     return null;
 *   }
 *   const profile = await me.profile();
 *   return profile.display;
 * });
 * ```
 */
export async function getMe(
  context:
    | {
        readonly zitadelAuth?: ZitadelAuthResult;
        readonly zitadelConnection?: ZitadelServerConnection;
      }
    | undefined,
): Promise<ZitadelMe | null> {
  return createMe(getAuth(context), context?.zitadelConnection);
}
