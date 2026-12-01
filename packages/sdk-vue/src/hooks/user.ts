import {
  getCurrentInstance,
  getCurrentScope,
  onMounted,
  onScopeDispose,
  shallowReactive,
  toRefs,
} from "vue";
import {
  type ZitadelUserSnapshot,
  type ZitadelSessionStoreOptions,
  requireHookContext,
  userStore,
} from "@zitadel/sdk-core/session";
import type { ZitadelUserResult } from "./types.js";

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
 * <script setup lang="ts">
 * import { useUser } from "@zitadel/sdk-vue";
 *
 * const { status, user } = useUser({ projectId: "296547382910273" });
 * </script>
 *
 * <template>
 *   <p v-if="status === 'authenticated'">Hello, {{ user?.display ?? user?.identifier }}</p>
 * </template>
 * ```
 *
 * @param options - Which project to read, as {@link useSession} takes them.
 * @returns The user snapshot and {@link ZitadelUserResult | refresh}, in the form the framework
 *   reads.
 * @see {@link useSession}
 */
export function useUser(options: ZitadelSessionStoreOptions = {}): ZitadelUserResult {
  requireHookContext("useUser", getCurrentScope() !== undefined);
  const store = userStore(options);
  const initial = store.getServerSnapshot();
  const state = shallowReactive<ZitadelUserSnapshot>({ ...initial });
  let unsubscribe = (): void => {};
  const subscribe = (): void => {
    const update = (): void => {
      Object.assign(state, store.getSnapshot());
    };
    unsubscribe = store.subscribe(update);
    update();
  };
  if (getCurrentInstance()) {
    onMounted(subscribe);
  } else {
    subscribe();
  }
  const refresh = store.refresh;
  onScopeDispose(() => {
    unsubscribe();
  });
  return { ...toRefs(state), refresh };
}
