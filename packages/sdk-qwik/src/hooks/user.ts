import { $, useStore, useVisibleTask$ } from "@qwik.dev/core";
import {
  type ZitadelSessionStoreOptions,
  type ZitadelUserSnapshot,
  userStore,
  requireHookContext,
} from "@zitadel/sdk-core/session";

/**
 * The state {@link useUser} returns: the user snapshot and a way to read it again.
 *
 * The snapshot part is flat plain data: `status`, `user`, `error` and `isRefreshing`. They are
 * documented on {@link ZitadelUserSnapshot}. The user never carries a token.
 */
export type ZitadelUserResult = ZitadelUserSnapshot & {
  /**
   * Reads the session again and updates every component that uses the same project.
   *
   * It is a Qwik QRL, so it is serializable and callable from other QRLs and event handlers.
   *
   * @returns The user snapshot of the newest read.
   */
  refresh: () => Promise<ZitadelUserSnapshot>;
};

type Mutable<T> = { -readonly [K in keyof T]: T[K] };

/**
 * Reads the signed-in user, for an app's own UI that only needs who is signed in.
 *
 * It shares the session read, so a page that uses both causes one request. It has the same status
 * rules: `loading` means unknown, `error` means no answer, and neither means signed out.
 *
 * @example
 * ```tsx
 * import { component$ } from "@qwik.dev/core";
 * import { useUser } from "@zitadel/sdk-qwik";
 *
 * export default component$(() => {
 *   const user = useUser({ projectId: "296547382910273" });
 *   return user.status === "authenticated" ? (
 *     <p>Hello, {user.user?.display ?? user.user?.identifier}</p>
 *   ) : null;
 * });
 * ```
 *
 * @param options - Which project to read, as {@link useSession} takes them.
 * @returns The user snapshot and {@link ZitadelUserResult | refresh}, in the form the framework
 *   reads.
 * @see {@link useSession}
 */
export function useUser(options: ZitadelSessionStoreOptions = {}): ZitadelUserResult {
  requireHookContext("useUser", true);
  const state = useStore<Mutable<ZitadelUserResult>>(
    {
      ...userStore(options).getServerSnapshot(),
      refresh: $(() => userStore(options).refresh()),
    },
    { deep: false },
  );
  // biome-ignore lint/correctness/noQwikUseVisibleTask: the subscription must start in the browser only, so the server render stays `loading` and reads nothing.
  useVisibleTask$(
    ({ cleanup }) => {
      const store = userStore(options);
      const apply = (): void => {
        const snapshot = store.getSnapshot();
        state.status = snapshot.status;
        state.user = snapshot.user;
        state.error = snapshot.error;
        state.isRefreshing = snapshot.isRefreshing;
      };
      apply();
      cleanup(store.subscribe(apply));
    },
    { strategy: "document-ready" },
  );
  return state;
}
