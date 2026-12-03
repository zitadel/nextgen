import { useId, useMemo, useSyncExternalStore } from "react";
import {
  type BindableStore,
  createResourceBinding,
  requireHookContext,
} from "@zitadel/sdk-core/session";

/**
 * Whether the code runs inside a component, which is where the framework's hooks work.
 *
 * @remarks
 * React has no public way to ask, so the probe calls a hook. Outside a component React logs its own
 * "Invalid hook call" error before the hook throws, so that log comes before this SDK's
 * `E_ZITADEL_HOOK_OUTSIDE_COMPONENT` error, which is the one that names the hook.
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
  store: BindableStore<S>,
): S & { refresh: () => Promise<S> } {
  requireHookContext(hook, insideComponent());
  const binding = useMemo(() => createResourceBinding(store), [store]);
  const state = useSyncExternalStore(binding.connect, binding.snapshot, () => binding.initial);
  return useMemo(() => ({ ...state, refresh: binding.refresh }), [state, binding]);
}
