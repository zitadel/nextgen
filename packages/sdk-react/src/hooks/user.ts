import { resourceStore } from "@zitadel/sdk-core/session";
import { useBindResource } from "./bind-resource.js";
import type { ZitadelUserResult } from "./types.js";

/**
 * Reads the signed-in user, for an app's own UI that only needs who is signed in.
 *
 * It is the same read as {@link useSession}: a page that uses both makes one request. It has the
 * same status rules: `loading` means unknown, `error` means no answer, and neither means signed out.
 * It reads the project that `configureZitadel()` set up in this browser page.
 *
 * @example
 * ```tsx
 * import { useUser } from "@zitadel/sdk-react";
 *
 * export function Greeting() {
 *   const { status, user } = useUser();
 *   return status === "authenticated" ? <p>Hello, {user?.display ?? user?.identifier}</p> : null;
 * }
 * ```
 *
 * @returns The user snapshot and {@link ZitadelUserResult | refresh}, in the form the framework
 *   reads.
 * @see {@link useSession}
 */
export function useUser(): ZitadelUserResult {
  return useBindResource("useUser", resourceStore("user"));
}
