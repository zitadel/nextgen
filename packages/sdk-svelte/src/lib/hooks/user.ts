import type { Readable } from "svelte/store";
import { type ZitadelResourceOptions, userStore } from "@zitadel/sdk-core/session";
import { bindResource } from "./bind-resource.js";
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
 * ```html
 * <script lang="ts">
 *   import { zitadelUser } from "@zitadel/sdk-svelte";
 *
 *   const user = zitadelUser({ projectId: "296547382910273" });
 * </script>
 *
 * {#if $user.status === "authenticated"}
 *   <p>Hello, {$user.user?.display ?? $user.user?.identifier}</p>
 * {/if}
 * ```
 *
 * @param options - Which project to read, as {@link zitadelSession} takes them.
 * @returns The user snapshot and {@link ZitadelUserResult | refresh}, in the form the framework
 *   reads.
 * @see {@link zitadelSession}
 */
export function zitadelUser(
  options: ZitadelResourceOptions = {},
): Readable<ZitadelUserResult> & Pick<ZitadelUserResult, "refresh"> {
  return bindResource("zitadelUser", userStore, options);
}
