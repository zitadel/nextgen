import { resourceStore } from "@zitadel/sdk-core/session";
import { bindResource } from "./bind-resource.js";
import type { ZitadelUserResult } from "./types.js";

/**
 * Reads the signed-in user, for an app's own UI that only needs who is signed in.
 *
 * It is the same read as {@link createSession}: a page that uses both makes one request. It has the
 * same status rules: `loading` means unknown, `error` means no answer, and neither means signed out.
 * It reads the project that `configureZitadel()` set up in this browser page.
 *
 * @example
 * ```tsx
 * import { createUser } from "@zitadel/sdk-solid";
 *
 * export function Greeting() {
 *   const user = createUser();
 *   return (
 *     <Show when={user.status === "authenticated"}>
 *       <p>Hello, {user.user?.display ?? user.user?.identifier}</p>
 *     </Show>
 *   );
 * }
 * ```
 *
 * @returns The user snapshot and {@link ZitadelUserResult | refresh}, in the form the framework
 *   reads.
 * @see {@link createSession}
 */
export function createUser(): ZitadelUserResult {
  return bindResource("createUser", resourceStore("user"));
}
