import { useBindResource } from "./bind-resource.js";
import type { ZitadelSessionResult } from "./types.js";

/**
 * Reads whether a user is signed in, and who, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up, so the hook takes no options.
 *
 * @example
 * ```tsx
 * import { component$ } from "@qwik.dev/core";
 * import { useSession } from "@zitadel/sdk-qwik";
 *
 * export default component$(() => {
 *   const session = useSession();
 *   if (session.status === "error") {
 *     return <span role="alert">Session unavailable</span>;
 *   }
 *   if (session.status === "authenticated") {
 *     return <a href="/profile">{session.session?.display ?? session.session?.identifier}</a>;
 *   }
 *   if (session.status === "unauthenticated") {
 *     return <a href="/login">Sign in</a>;
 *   }
 *   return null;
 * });
 * ```
 *
 * @returns The session's fields, and `refresh`.
 */
export function useSession(): ZitadelSessionResult {
  return useBindResource("useSession", "session");
}
