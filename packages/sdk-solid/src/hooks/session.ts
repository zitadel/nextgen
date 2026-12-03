import { resourceStore } from "@zitadel/sdk-core/session";

import { bindResource } from "./bind-resource.js";
import type { ZitadelSessionResult } from "./types.js";

/**
 * Reads whether a user is signed in, and who, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up, so the hook takes no options.
 *
 * @example
 * ```tsx
 * import { Match, Switch } from "solid-js";
 * import { createSession } from "@zitadel/sdk-solid";
 *
 * export function AccountMenu() {
 *   const session = createSession();
 *   return (
 *     <Switch>
 *       <Match when={session.status === "error"}>
 *         <span role="alert">Session unavailable</span>
 *       </Match>
 *       <Match when={session.status === "authenticated"}>
 *         <a href="/profile">{session.session?.display ?? session.session?.identifier}</a>
 *       </Match>
 *       <Match when={session.status === "unauthenticated"}>
 *         <a href="/login">Sign in</a>
 *       </Match>
 *     </Switch>
 *   );
 * }
 * ```
 *
 * @returns The session's fields, and `refresh`.
 */
export function createSession(): ZitadelSessionResult {
  return bindResource("createSession", resourceStore("session"));
}
