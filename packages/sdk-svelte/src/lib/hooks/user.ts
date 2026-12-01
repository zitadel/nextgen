import {
  type ZitadelSessionStoreOptions,
  type ZitadelUserSnapshot,
  userStore,
  requireHookContext,
} from "@zitadel/sdk-core/session";
import { type Readable, readable } from "svelte/store";

/**
 * The state {@link zitadelUser} holds: the user snapshot and a way to read it again.
 *
 * The snapshot part is flat plain data: `status`, `user`, `error` and `isRefreshing`. They are
 * documented on {@link ZitadelUserSnapshot}. The user never carries a token.
 */
export type ZitadelUserResult = ZitadelUserSnapshot & {
  /**
   * Reads the session again and updates every component that uses the same project.
   *
   * @returns The user snapshot of the newest read.
   */
  refresh: () => Promise<ZitadelUserSnapshot>;
};

/**
 * Reads the signed-in user, for an app's own UI that only needs who is signed in.
 *
 * It shares the session read, so a page that uses both causes one request. It has the same status
 * rules: `loading` means unknown, `error` means no answer, and neither means signed out.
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
  requireHookContext("zitadelUser", true);
  const store = userStore(options);
  const result = (): ZitadelUserResult => ({ ...store.getSnapshot(), refresh: store.refresh });
  const { subscribe } = readable<ZitadelUserResult>(
    { ...store.getServerSnapshot(), refresh: store.refresh },
    (set) => {
      let active = true;
      queueMicrotask(() => {
        if (active) {
          set(result());
        }
      });
      const unsubscribe = store.subscribe(() => {
        set(result());
      });
      return () => {
        active = false;
        unsubscribe();
      };
    },
  );
  return { subscribe, refresh: store.refresh };
}
