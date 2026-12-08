import "server-only";

import { createMe, type ZitadelMe } from "@zitadel/sdk-core/me";

import { authConnection, getAuth, type ZitadelAuthOptions } from "./auth.js";

/**
 * Reads the signed-in user's own data in a React Server Component, a Route Handler or a Server
 * Action.
 *
 * It is the server counterpart of the browser hooks such as `useMyProfile`: it answers `null` when
 * nobody is signed in, and otherwise an object with one method per read, which takes the same
 * options as its hook and resolves with the same data as that hook's `data`. It judges the session
 * with {@link getAuth}, so it has the same matcher precondition, and each method reads from the
 * backend with the session token {@link getAuth} verified. A method rejects when the backend
 * refuses the read or cannot be reached.
 *
 * Naming: a server read is get<Resource>, and this one reads the signed-in user, so it is getMe. It
 * takes the same options as {@link getAuth} and is async for the same reason: it reads the request
 * from the async context that Next.js provides.
 *
 * @param options - Verification settings, which must match the middleware's; see
 *   {@link ZitadelAuthOptions}. The backend and the project come from the same options.
 * @returns The signed-in user's reads, or `null` when nobody is signed in.
 *
 * @example
 * ```tsx
 * import { getMe } from "@zitadel/sdk-next/server";
 *
 * export default async function Account() {
 *   const me = await getMe();
 *   if (me === null) {
 *     return <p>Not signed in</p>;
 *   }
 *   const profile = await me.profile();
 *   return <p>Hello {profile.display}</p>;
 * }
 * ```
 */
export async function getMe(options: ZitadelAuthOptions = {}): Promise<ZitadelMe | null> {
  return createMe(await getAuth(options), authConnection(options));
}
