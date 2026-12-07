import type { Readable } from "svelte/store";
import { resourceStore } from "@zitadel/sdk-core/session";
import { bindResource } from "./bind-resource.js";
import type { ZitadelUserResult } from "./types.js";

/**
 * Reads the signed-in user, for an app's own UI that only needs who is signed in.
 *
 * It is the same read as {@link useSession}: a page that uses both makes one request. It has
 * the same status rules: `loading` means unknown, `error` means no answer, and neither means signed
 * out. It reads the project that `configureZitadel()` set up, so the function takes no options.
 *
 * Inside a component the readable starts at `loading`, the value the server rendered, and takes the
 * store's answer one microtask later, so the page hydrates. Outside a component it starts at the
 * store's current answer, so a one-shot `get(useUser())` returns it.
 *
 * @example
 * ```html
 * <script lang="ts">
 *   import { useUser } from "@zitadel/sdk-svelte";
 *
 *   const user = useUser();
 * </script>
 *
 * {#if $user.status === "authenticated"}
 *   <p>Hello, {$user.user?.display ?? $user.user?.identifier}</p>
 * {/if}
 * ```
 *
 * @returns The user snapshot and {@link ZitadelUserResult | refresh}, in the form the framework
 *   reads.
 * @see {@link useSession}
 */
export function useUser(): Readable<ZitadelUserResult> & Pick<ZitadelUserResult, "refresh"> {
  return bindResource("useUser", resourceStore("user"));
}
