import {
  type ZitadelSessionSnapshot,
  type ZitadelSessionStoreOptions,
  sessionStore,
} from "@zitadel/sdk-core/session";
import {
  getCurrentInstance,
  onMounted,
  onScopeDispose,
  type Ref,
  shallowReactive,
  toRefs,
} from "vue";

/**
 * The state {@link useSession} returns: the session snapshot as refs and a way to read it again.
 *
 * The snapshot part is `status`, `session`, `error` and `isRefreshing`, each one a read-only ref
 * that is documented on {@link ZitadelSessionSnapshot}. They are separate refs, so destructuring the
 * result keeps them reactive. The session never carries a token, because the token is an `HttpOnly`
 * cookie that client code cannot read.
 */
export type ZitadelSessionResult = {
  readonly [K in keyof ZitadelSessionSnapshot]: Readonly<Ref<ZitadelSessionSnapshot[K]>>;
} & {
  /**
   * Reads the session again and updates every component that uses the same project.
   *
   * Call it from the `@flowComplete` handler of {@link ZitadelLogin} or the `@signout` handler of
   * {@link ZitadelLogout} or {@link ZitadelSession} to update the UI in place instead
   * of waiting for the next page load. It resolves with the snapshot of the newest read, which can
   * be a read that started after this call, and it never rejects. A failed read resolves with a
   * snapshot whose `error` is set, and the earlier answer stays visible.
   *
   * @returns The snapshot of the newest read.
   */
  refresh: () => Promise<ZitadelSessionSnapshot>;
};

/**
 * Reads whether a user is signed in, and who, for an app's own UI.
 *
 * Use it for header navigation, account menus and route guards, where the stock
 * {@link ZitadelSession} card is not enough. It binds Vue to {@link sessionStore} with a
 * `shallowReactive` state that it updates from the store and returns as refs: the first component
 * that uses it asks the server, with the same
 * `GET /sessions/me` read that the {@link ZitadelSession} card performs, and every component that
 * resolves to the same project and proxy path shares that one read, so a header, a menu and a
 * guard cause one request. When the last component leaves, the read is dropped one microtask
 * later, so a later mount reads again.
 *
 * On a server, and during hydration, the composable returns the `loading` status and reads
 * nothing, so the first client render matches the server markup. Treat `loading` as unknown, not
 * as signed out. A failed read does not mean signed out either: the `error` status means no answer
 * exists yet, and a later failed refresh keeps the last answer and reports `error` beside it, so
 * signed-in UI does not vanish on a transient failure. Do not redirect to the sign-in page on
 * `error`.
 *
 * Sign-in and sign-out navigate (`postSignInUrl`, `postSignOutUrl`), and the next page load reads
 * the session again. To update in place instead, call `refresh` from the widget handlers.
 *
 * @example
 * ```html
 * <script setup lang="ts">
 * import { useSession } from "@zitadel/sdk-vue";
 *
 * const { status, session } = useSession({ projectId: "296547382910273" });
 * </script>
 *
 * <template>
 *   <span v-if="status === 'loading'" />
 *   <span v-else-if="status === 'error'" role="alert">Session unavailable</span>
 *   <a v-else-if="status === 'authenticated'" href="/profile">
 *     {{ session?.display ?? session?.identifier ?? "Account" }}
 *   </a>
 *   <a v-else href="/login">Sign in</a>
 * </template>
 * ```
 *
 * @example
 * ```html
 * <script setup lang="ts">
 * // Update the menu in place after the widget signs the user in.
 * import { ZitadelLogin, useSession } from "@zitadel/sdk-vue";
 *
 * const { refresh } = useSession();
 * </script>
 *
 * <template>
 *   <ZitadelLogin @flowComplete="() => refresh()" />
 * </template>
 * ```
 *
 * @param options - Which project to read: `project`, `projectId` and `proxyPath`, as the widgets
 *   take them. Unset values fall back to {@link configureZitadel}, and the proxy path then to
 *   `/__nextgen`. Without any project id the snapshot is an `error` with the code
 *   `session.no_project`, which is a misconfiguration and not a signed-out visitor.
 * @returns The snapshot as refs and {@link ZitadelSessionResult | refresh}. The session holds
 *   `userId`, `identifier`, `identifierProperty` and `display`, and never a token.
 * @see {@link sessionStore}
 * @see {@link getSession}
 */
export function useSession(options: ZitadelSessionStoreOptions = {}): ZitadelSessionResult {
  const store = sessionStore(options);
  const state = shallowReactive<ZitadelSessionSnapshot>({ ...store.getServerSnapshot() });
  const bind = (): void => {
    const sync = (): void => {
      Object.assign(state, store.getSnapshot());
    };
    onScopeDispose(store.subscribe(sync));
    sync();
  };
  if (getCurrentInstance()) {
    // Subscribing after mount keeps hydration on the server's loading snapshot.
    onMounted(bind);
  } else {
    bind();
  }
  return { ...toRefs(state), refresh: store.refresh };
}
