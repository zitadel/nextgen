import * as React from "react";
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
 * import { useUser } from "@zitadel/sdk-react";
 *
 * export function Greeting() {
 *   const { status, user } = useUser({ projectId: "296547382910273" });
 *   return status === "authenticated" ? <p>Hello, {user?.display ?? user?.identifier}</p> : null;
 * }
 * ```
 *
 * @param options - Which project to read, as {@link useSession} takes them.
 * @returns The user snapshot and {@link ZitadelUserResult | refresh}, in the form the framework
 *   reads.
 * @see {@link useSession}
 */
export function useUser(options: ZitadelSessionStoreOptions = {}): ZitadelUserResult {
  requireHookContext("useUser");
  const store = userStore(options);
  const initial = store.getServerSnapshot();
  const snapshot = React.useSyncExternalStore(store.subscribe, store.getSnapshot, () => initial);
  const refresh = store.refresh;
  return React.useMemo(() => ({ ...snapshot, refresh }), [snapshot, refresh]);
}
