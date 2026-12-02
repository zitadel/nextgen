import { useId, useMemo, useSyncExternalStore } from "react";
import {
  type BindableStore,
  type ZitadelResourceOptions,
  requireHookContext,
} from "@zitadel/sdk-core/session";

/**
 * Whether the code runs inside a component, which is where the framework's hooks work. The probe is a
 * hook call that throws outside a component, so a `false` names the hook in the guard's message.
 *
 * @returns `true` inside a component, `false` outside one.
 */
function insideComponent(): boolean {
  try {
    // biome-ignore lint/correctness/useHookAtTopLevel: the probe runs on every render, so the hook order never changes; it only detects a missing component.
    useId();
    return true;
  } catch {
    return false;
  }
}

/**
 * What a bound resource returns: each snapshot field as a plain value, and `refresh`.
 *
 * @typeParam S - The snapshot of the resource.
 */
type BoundResource<S> = S & {
  /**
   * Reads the resource again and resolves with the snapshot of the newest read.
   */
  refresh: () => Promise<S>;
};

/**
 * Binds one resource store to React, in the shape every hook of this SDK shares.
 *
 * Each hook is one call of it, so the hooks cannot drift apart. In order it runs the guard
 * (`requireHookContext`), looks the store up for the options as passed, builds the framework's
 * state from the store's initial snapshot, subscribes, takes `refresh` from the store, registers
 * the cleanup and returns the result. `useSyncExternalStore` subscribes after the commit, renders
 * the initial snapshot on a server and during hydration, and removes the subscription on unmount.
 * It is named `useBindResource` and not `bindResource`, as in the other SDKs, because React's
 * rules of hooks allow hook calls only in functions named `use…`.
 *
 * @param hook - The hook's name, for the guard's message.
 * @param lookup - Returns the store for the options, such as `sessionStore`.
 * @param options - Which project and proxy path to read; they fall back to `configureZitadel`.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 * @throws Nothing from the guard, which does not apply in React; React's own check rejects a hook
 *   call outside a component.
 */
export function useBindResource<S extends object>(
  hook: string,
  lookup: (options: ZitadelResourceOptions) => BindableStore<S>,
  options: ZitadelResourceOptions,
): BoundResource<S> {
  requireHookContext(hook, insideComponent());
  const store = lookup(options);
  const initial = store.getServerSnapshot();
  const state = useSyncExternalStore(store.subscribe, store.getSnapshot, () => initial);
  const refresh = store.refresh;
  return useMemo(() => ({ ...state, refresh }), [state, refresh]);
}
