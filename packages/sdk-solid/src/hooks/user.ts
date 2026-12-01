import { getOwner, onCleanup, onMount } from "solid-js";
import { createStore, reconcile } from "solid-js/store";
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
  const initial = store.getServerSnapshot();
  const [snapshot, setSnapshot] = createStore<ZitadelUserSnapshot>({ ...initial });
  let unsubscribe = (): void => {};
  onMount(() => {
    const update = (): void => {
      setSnapshot(reconcile({ ...store.getSnapshot() }));
    };
    unsubscribe = store.subscribe(update);
    update();
  });
  const refresh = store.refresh;
  onCleanup(() => {
    unsubscribe();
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
    refresh,
  };
}
