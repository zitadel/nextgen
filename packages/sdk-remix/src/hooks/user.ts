import { bindResource } from "./bind-resource.js";
import type { ZitadelRemixHandle, ZitadelUserResult } from "./types.js";

/**
 * Reads the signed-in user, for a Remix component that only needs who is signed in.
 *
 * It is the same read as {@link useSession}: a page that uses both makes one request. It has the
 * same status rules: `loading` means unknown, `error` means no answer, and neither means signed out.
 * It reads the project that `configureZitadel()` set up in this browser page. Call it in the
 * component's setup scope, with the `handle` the component receives, and read the result in the
 * render function.
 *
 * @example
 * ```tsx
 * import { useUser } from "@zitadel/sdk-remix/components";
 * import type { Handle } from "remix/component";
 *
 * export function Greeting(handle: Handle) {
 *   const user = useUser(handle);
 *   return () => (
 *     <p>
 *       {user.status === "authenticated" ? `Hello, ${user.user?.display ?? user.user?.identifier}` : ""}
 *     </p>
 *   );
 * }
 * ```
 *
 * @param handle - The component's handle, which the component receives as its first argument.
 * @returns The user snapshot and {@link ZitadelUserResult | refresh}, read during render.
 * @see {@link useSession}
 */
export function useUser(handle: ZitadelRemixHandle): ZitadelUserResult {
  return bindResource(handle, "useUser", "user");
}
