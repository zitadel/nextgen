import { $, useStore, useVisibleTask$ } from "@qwik.dev/core";
import {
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
  requireHookContext("useUser");
  const initial = userStore(options).getServerSnapshot();
  const refresh = $(() => userStore(options).refresh());
  const state = useStore<ZitadelUserResult>({ ...initial, refresh }, { deep: false });
  // biome-ignore lint/correctness/noQwikUseVisibleTask: the subscription must start in the browser only, so the server render stays `loading` and reads nothing.
  useVisibleTask$(
    ({ cleanup }) => {
      const store = userStore(options);
      const update = (): void => {
        Object.assign(state, store.getSnapshot());
      };
      const unsubscribe = store.subscribe(update);
      update();
      cleanup(unsubscribe);
    },
    { strategy: "document-ready" },
  );
  return state;
}
