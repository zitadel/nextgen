import { useId, useMemo, useSyncExternalStore } from "react";
import {
  type ZitadelBindableStore,
  createResourceBinding,
  requireHookContext,
} from "@zitadel/sdk-core/session";

/**
 * Whether the code runs inside a component, which is where the framework's hooks work.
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
 * Binds one store to React: its snapshot, and `refresh`.
 *
 * @param hook - The hook's name, for the guard's message.
 * @param store - The store to bind, such as `sessionStore()`.
 * @returns The snapshot's fields and `refresh`.
 */
export function useBindResource<S extends object>(
  hook: string,
  store: ZitadelBindableStore<S>,
): S & { refresh: () => Promise<S> } {
  requireHookContext(hook, insideComponent());
  const binding = useMemo(() => createResourceBinding(store), [store]);
  const state = useSyncExternalStore(binding.connect, binding.snapshot, () => binding.initial);
  return useMemo(() => ({ ...state, refresh: binding.refresh }), [state, binding]);
}
