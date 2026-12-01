import { type Readable, readable } from "svelte/store";
import {
  type ZitadelSessionStoreOptions,
  requireHookContext,
  userStore,
} from "@zitadel/sdk-core/session";
import type { ZitadelUserResult } from "./types";

/**
 * Reads the signed-in user, for an app's own UI that only needs who is signed in.
 *
 * It shares the session read of the same options, so a page that uses both with the same options
 * causes one request. Handles are keyed on the options as passed, and the project is read per
 * request. It has the same status rules: `loading` means unknown, `error` means no answer, and
 * neither means signed out.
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
  options: ZitadelSessionStoreOptions = {},
): Readable<ZitadelUserResult> & Pick<ZitadelUserResult, "refresh"> {
  requireHookContext("zitadelUser");
  const store = userStore(options);
  const initial: ZitadelUserResult = { ...store.getServerSnapshot(), refresh: store.refresh };
  const { subscribe } = readable<ZitadelUserResult>(initial, (set) => {
    let active = true;
    const update = (): void => {
      set({ ...store.getSnapshot(), refresh: store.refresh });
    };
    const unsubscribe = store.subscribe(update);
    queueMicrotask(() => {
      if (active) {
        update();
      }
    });
    return () => {
      active = false;
      unsubscribe();
    };
  });
  const refresh = store.refresh;
  return { subscribe, refresh };
}
