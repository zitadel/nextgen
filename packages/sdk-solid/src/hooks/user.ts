import { getOwner } from "solid-js";
import {
  type ZitadelSessionStoreOptions,
  type ZitadelUserSnapshot,
  userStore,
  requireHookContext,
} from "@zitadel/sdk-core/session";
import { onCleanup, onMount } from "solid-js";
import { createStore, reconcile } from "solid-js/store";

/**
 * The state {@link createUser} returns: the user snapshot and a way to read it again.
 *
 * The snapshot part is flat plain data: `status`, `user`, `error` and `isRefreshing`. They are
 * documented on {@link ZitadelUserSnapshot}. Read them through the result, as in `user.status`,
 * so the read stays reactive. The user never carries a token.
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
 * ```tsx
 * import { createUser } from "@zitadel/sdk-solid";
 *
 * export function Greeting() {
 *   const user = createUser({ projectId: "296547382910273" });
 *   return (
 *     <Show when={user.status === "authenticated"}>
 *       <p>Hello, {user.user?.display ?? user.user?.identifier}</p>
 *     </Show>
 *   );
 * }
 * ```
 *
 * @param options - Which project to read, as {@link createSession} takes them.
 * @returns The user snapshot and {@link ZitadelUserResult | refresh}, in the form the framework
 *   reads.
 * @see {@link createSession}
 */
export function createUser(options: ZitadelSessionStoreOptions = {}): ZitadelUserResult {
  requireHookContext("createUser", getOwner() !== null);
  const store = userStore(options);
  const [snapshot, setSnapshot] = createStore<ZitadelUserSnapshot>({
    ...store.getServerSnapshot(),
  });
  onMount(() => {
    const update = (): void => {
      setSnapshot(reconcile({ ...store.getSnapshot() }));
    };
    const unsubscribe = store.subscribe(update);
    update();
    onCleanup(unsubscribe);
  });
  return {
    get status() {
      return snapshot.status;
    },
    get user() {
      return snapshot.user;
    },
    get error() {
      return snapshot.error;
    },
    get isRefreshing() {
      return snapshot.isRefreshing;
    },
    refresh: store.refresh,
  };
}
