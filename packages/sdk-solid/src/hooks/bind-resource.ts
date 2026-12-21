import { getOwner, onCleanup, onMount } from "solid-js";
import { createStore, reconcile } from "solid-js/store";
import {
  type ZitadelBindableStore,
  createResourceBinding,
  requireHookContext,
  resourceStore,
  type ZitadelResourceKind,
  type ZitadelResourceOptions,
  type ZitadelResourceSnapshots,
  type ZitadelHookLifecycle,
  type ZitadelActionsOf,
  type ZitadelResourceResult,
} from "@zitadel/sdk-core/session";

/**
 * Binds one store to Solid: its fields as reactive getters, `refresh` and the store's actions.
 *
 * Solid's lifecycle connects the binding once the component is mounted, so a hydrating render
 * matches the server's markup, and disconnects it when the owner is cleaned up. Solid runs a mount
 * callback registered after the mount too, so the binding always waits for it.
 *
 * @param hook - The hook's name, for the guard's message.
 * @param store - The store to bind, such as `sessionStore()`.
 * @returns The snapshot's fields, `refresh` and the actions, if the store has any.
 */
function bindStore<S extends object, A extends object>(
  hook: string,
  store: ZitadelBindableStore<S, A>,
): ZitadelResourceResult<S, A> {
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
  const result = { refresh: binding.refresh, ...binding.actions } as ZitadelResourceResult<S, A>;
  for (const key of binding.fields) {
    Object.defineProperty(result, key, {
      enumerable: true,
      get: () => state[key],
    });
  }
  return result;
}

/**
 * Binds a resource, named by kind, to the framework's reactivity. Every hook of this SDK is one call
 * of it, so a new resource needs no binding code of its own.
 *
 * @param hook - The hook's name, for the guard's message.
 * @param kind - Which resource to bind, such as `session` or `myProfile`.
 * @param options - The options of the read, for a resource that takes them.
 * @returns The resource's fields, `refresh` and its actions, in the form this framework reads.
 */
export function bindResource<K extends ZitadelResourceKind>(
  hook: string,
  kind: K,
  options?: ZitadelResourceOptions[K],
): ZitadelResourceResult<ZitadelResourceSnapshots[K], ZitadelActionsOf<K>> {
  return bindStore(hook, resourceStore(kind, options));
}
