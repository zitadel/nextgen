import type { Readable } from "svelte/store";
import { resourceStore } from "@zitadel/sdk-core/session";

import { bindResource } from "./bind-resource.js";
import type { ZitadelSessionResult } from "./types.js";

/**
 * Reads whether a user is signed in, and who, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up, so the function takes no options.
 *
 * Inside a component the readable starts at `loading`, the value the server rendered, and takes the
 * store's answer one microtask later, so the page hydrates. Outside a component it starts at the
 * store's current answer, so a one-shot `get(zitadelSession())` returns it.
 *
 * @example
 * ```html
 * <script lang="ts">
 *   import { zitadelSession } from "@zitadel/sdk-svelte";
 *
 *   const session = zitadelSession();
 * </script>
 *
 * {#if $session.status === "error"}
 *   <span role="alert">Session unavailable</span>
 * {:else if $session.status === "authenticated"}
 *   <a href="/profile">{$session.session?.display ?? $session.session?.identifier}</a>
 * {:else if $session.status === "unauthenticated"}
 *   <a href="/login">Sign in</a>
 * {/if}
 * ```
 *
 * @returns A readable of the session, with `refresh`.
 */
export function zitadelSession(): Readable<ZitadelSessionResult> &
  Pick<ZitadelSessionResult, "refresh"> {
  return bindResource("zitadelSession", resourceStore("session"));
}
