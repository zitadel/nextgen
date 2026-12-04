import { getOwner, onCleanup, onMount } from "solid-js";
import { createStore, reconcile } from "solid-js/store";
import {
  type ZitadelBindableStore,
  createResourceBinding,
  requireHookContext,
  type ZitadelHookLifecycle,
  type ZitadelResourceResult,
} from "@zitadel/sdk-core/session";

/**
 * Binds one store to Solid: its fields as reactive getters, and `refresh`.
 *
 * Solid's lifecycle connects the binding once the component is mounted, so a hydrating render
 * matches the server's markup, and disconnects it when the owner is cleaned up. Solid runs a mount
 * callback registered after the mount too, so the binding always waits for it.
 *
 * @param hook - The hook's name, for the guard's message.
 * @param store - The store to bind, such as `sessionStore()`.
 * @returns The snapshot's fields and `refresh`.
 */
export function bindResource<S extends object>(
  hook: string,
  store: ZitadelBindableStore<S>,
): ZitadelResourceResult<S> {
  requireHookContext(hook, getOwner() !== null);
  const lifecycle: ZitadelHookLifecycle = {
    mounted: false,
    afterMount: (start) => {
      onMount(start);
    },
    onDispose: (stop) => {
      onCleanup(stop);
    },
  };
  const binding = createResourceBinding(store);
  const [state, setState] = createStore<S>({ ...binding.first(lifecycle) });
  binding.attach(lifecycle, (snapshot) => {
    setState(reconcile<S, S>({ ...snapshot }));
  });
  const result = { refresh: binding.refresh } as ZitadelResourceResult<S>;
  for (const key of binding.fields) {
    Object.defineProperty(result, key, {
      enumerable: true,
      get: () => state[key],
    });
  }
  return result;
}
