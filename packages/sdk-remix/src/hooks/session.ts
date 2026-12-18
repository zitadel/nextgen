import { bindResource } from "./bind-resource.js";
import type { ZitadelRemixHandle, ZitadelSessionResult } from "./types.js";

/**
 * Reads whether a user is signed in, and who, for a Remix component's own UI.
 *
 * Call it in the component's setup scope, with the `handle` the component receives, and read the
 * result in the render function. The store reads the project that `configureZitadel()` set up, so
 * the hook takes no options. Every component on the page shares one read, and the component renders
 * again when that read changes or when {@link ZitadelSessionResult.refresh | refresh} is called. On
 * the server the component renders the server's snapshot, which is loading until the browser reads
 * the session. Nothing is read or subscribed to on the server.
 *
 * @example
 * ```tsx
 * import { useSession } from "@zitadel/sdk-remix";
 * import type { Handle } from "remix/component";
 *
 * export function AccountMenu(handle: Handle) {
 *   const session = useSession(handle);
 *   return () => (
 *     <a href={session.status === "authenticated" ? "/profile" : "/login"}>
 *       {session.session?.display ?? session.session?.identifier ?? "Sign in"}
 *     </a>
 *   );
 * }
 * ```
 *
 * @param handle - The component's handle, which the component receives as its first argument.
 * @returns The session's fields, and `refresh`.
 */
export function useSession(handle: ZitadelRemixHandle): ZitadelSessionResult {
  return bindResource(handle, "useSession", "session");
}
