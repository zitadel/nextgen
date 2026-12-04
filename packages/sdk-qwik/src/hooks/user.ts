import { useBindResource } from "./bind-resource.js";
import type { ZitadelUserResult } from "./types.js";

/**
 * Reads the signed-in user, for an app's own UI that only needs who is signed in.
 *
 * It is the same read as {@link useSession}: a page that uses both makes one request. It has the
 * same status rules: `loading` means unknown, `error` means no answer, and neither means signed
 * out. It reads the project that `configureZitadel()` set up in this browser page.
 *
 * @example
 * ```tsx
 * import { component$ } from "@qwik.dev/core";
 * import { useUser } from "@zitadel/sdk-qwik";
 *
 * export default component$(() => {
 *   const user = useUser();
 *   return user.status === "authenticated" ? (
 *     <p>Hello, {user.user?.display ?? user.user?.identifier}</p>
 *   ) : null;
 * });
 * ```
 *
 * @returns The user snapshot and {@link ZitadelUserResult | refresh}, in the form the framework
 *   reads.
 * @see {@link useSession}
 */
export function useUser(): ZitadelUserResult {
  return useBindResource("useUser", "user");
}
