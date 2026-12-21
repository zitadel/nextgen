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

import type { ZitadelRemixHandle } from "./types.js";

/**
 * Binds one store to a Remix component: its fields as getters that read the latest snapshot,
 * `refresh` and the store's actions.
 *
 * Remix runs a component's setup once and renders again on each `handle.update()`, so the binding
 * keeps the latest snapshot in the setup scope and asks the component to render when the store
 * changes. Its first value is the server's snapshot, so a server render and the first browser render
 * match. The store is read and subscribed to only in a queued task, which Remix never runs on the
 * server, and the subscription stops when `handle.signal` aborts.
 *
 * @param handle - The component's handle, which the hook was called with.
 * @param hook - The hook's name, for the guard's message.
 * @param store - The store to bind, such as `sessionStore()`.
 * @returns The snapshot's fields, `refresh` and the actions, if the store has any.
 */
function bindStore<S extends object, A extends object>(
  handle: ZitadelRemixHandle,
  hook: string,
  store: ZitadelBindableStore<S, A>,
): ZitadelResourceResult<S, A> {
  requireHookContext(hook, handle !== undefined && handle !== null);
  const lifecycle: ZitadelHookLifecycle = {
    mounted: false,
    afterMount: (start) => {
      handle.queueTask(() => {
        start();
      });
    },
    onDispose: (stop) => {
      if (handle.signal.aborted) {
        stop();
        return;
      }
      handle.signal.addEventListener("abort", stop, { once: true });
    },
  };
  const binding = createResourceBinding(store);
  let current: S = binding.first(lifecycle);
  binding.attach(lifecycle, (snapshot) => {
    current = snapshot;
    void handle.update();
  });
  const result = { refresh: binding.refresh, ...binding.actions } as ZitadelResourceResult<S, A>;
  for (const key of binding.fields) {
    Object.defineProperty(result, key, {
      enumerable: true,
      get: () => current[key],
    });
  }
  return result;
}

/**
 * Binds a resource, named by kind, to a Remix component. Every hook of this SDK is one call of it,
 * so a new resource needs no binding code of its own.
 *
 * @param handle - The component's handle, which the hook was called with.
 * @param hook - The hook's name, for the guard's message.
 * @param kind - Which resource to bind, such as `session` or `myProfile`.
 * @param options - The options of the read, for a resource that takes them.
 * @returns The resource's fields, `refresh` and its actions.
 */
export function bindResource<K extends ZitadelResourceKind>(
  handle: ZitadelRemixHandle,
  hook: string,
  kind: K,
  options?: ZitadelResourceOptions[K],
): ZitadelResourceResult<ZitadelResourceSnapshots[K], ZitadelActionsOf<K>> {
  return bindStore(handle, hook, resourceStore(kind, options));
}
