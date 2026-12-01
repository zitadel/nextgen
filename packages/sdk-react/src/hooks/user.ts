import {
  type ZitadelSessionStoreOptions,
  type ZitadelUserSnapshot,
  userStore,
  requireHookContext,
} from "@zitadel/sdk-core/session";
import * as React from "react";

/**
 * The state {@link useUser} returns: the user snapshot and a way to read it again.
 *
 * The snapshot part is `status`, `user`, `error` and `isRefreshing`, documented on
 * {@link ZitadelUserSnapshot}. The user never carries a token.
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
 * import { useUser } from "@zitadel/sdk-react";
 *
 * export function Greeting() {
 *   const { status, user } = useUser({ projectId: "296547382910273" });
 *   return status === "authenticated" ? <p>Hello, {user?.display ?? user?.identifier}</p> : null;
 * }
 * ```
 *
 * @param options - Which project to read, as {@link useSession} takes them.
 * @returns The user snapshot and {@link ZitadelUserResult | refresh}.
 * @see {@link useSession}
 */
export function useUser(options: ZitadelSessionStoreOptions = {}): ZitadelUserResult {
  requireHookContext("useUser", true);
  const store = userStore(options);
  const snapshot = React.useSyncExternalStore(
    store.subscribe,
    store.getSnapshot,
    store.getServerSnapshot,
  );
  return React.useMemo(() => ({ ...snapshot, refresh: store.refresh }), [snapshot, store]);
}
