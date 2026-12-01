import {
  type ZitadelSessionStoreOptions,
  type ZitadelUserSnapshot,
  userStore,
} from "@zitadel/sdk-core/session";
import {
  getCurrentInstance,
  getCurrentScope,
  onMounted,
  onScopeDispose,
  type Ref,
  shallowReactive,
  toRefs,
} from "vue";

/**
 * The state {@link useUser} returns: the user snapshot and a way to read it again.
 *
 * The snapshot part is flat plain data: `status`, `user`, `error` and `isRefreshing`. They are
 * documented on {@link ZitadelUserSnapshot}. Each one is a read-only ref, so destructuring the
 * result keeps them reactive. The user never carries a token.
 */
export type ZitadelUserResult = {
  readonly [K in keyof ZitadelUserSnapshot]: Readonly<Ref<ZitadelUserSnapshot[K]>>;
} & {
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
 * It shares the session read of {@link useSession}, so a page that uses both causes one request. It
 * has the same status rules: `loading` means unknown, `error` means no answer, and neither means
 * signed out.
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
  if (getCurrentScope() === undefined) {
    throw new Error(
      "useUser() must be called in a component's setup, or in an effect scope, so that its subscription can be removed.",
    );
  }
  const store = userStore(options);
  const state = shallowReactive<ZitadelUserSnapshot>({ ...store.getServerSnapshot() });
  const bind = (): void => {
    const sync = (): void => {
      Object.assign(state, store.getSnapshot());
    };
    onScopeDispose(store.subscribe(sync));
    sync();
  };
  if (getCurrentInstance()) {
    onMounted(bind);
  } else {
    bind();
  }
  return { ...toRefs(state), refresh: store.refresh };
}
