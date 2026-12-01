import type { ZitadelResourceOptions } from "@zitadel/sdk-core/session";
import { useBindResource } from "./bind-resource.js";
import type { ZitadelUserResult } from "./types.js";

/**
 * Reads the signed-in user, for an app's own UI that only needs who is signed in.
 *
 * It shares the session read of the same options, so a page that uses both with the same options
 * causes one request. Handles are keyed on the options as passed, and the project is read per
 * request. It has the same status rules: `loading` means unknown, `error` means no answer, and
 * neither means signed out. It has the same lifetime too: the answer is kept for one second after
 * the final leave, and a mounted hook reads again only on refresh, so a change of the
 * configuration does not restart it.
 *
 * @example
 * ```tsx
 * import { component$ } from "@qwik.dev/core";
 * import { useUser } from "@zitadel/sdk-qwik";
 *
 * export default component$(() => {
 *   const user = useUser({ projectId: "296547382910273" });
 *   return user.status === "authenticated" ? (
 *     <p>Hello, {user.user?.display ?? user.user?.identifier}</p>
 *   ) : null;
 * });
 * ```
 *
 * @param options - Which project to read, as {@link useSession} takes them.
 * @returns The user snapshot and {@link ZitadelUserResult | refresh}, in the form the framework
 *   reads.
 * @see {@link useSession}
 */
export function useUser(options: ZitadelResourceOptions = {}): ZitadelUserResult {
  return useBindResource("useUser", "user", options);
}
