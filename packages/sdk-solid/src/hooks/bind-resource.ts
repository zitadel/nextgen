import { getOwner, onCleanup, onMount } from "solid-js";
import { createStore, reconcile } from "solid-js/store";
import {
  type ZitadelBindableStore,
  createResourceBinding,
  requireHookContext,
} from "@zitadel/sdk-core/session";

type BoundResource<S> = S & {
  refresh: () => Promise<S>;
};

/**
 * Binds one store to Solid: its fields as reactive getters, and `refresh`.
 *
 * @param hook - The hook's name, for the guard's message.
 * @param store - The store to bind, such as `sessionStore()`.
 * @returns The snapshot's fields and `refresh`.
 */
export function bindResource<S extends object>(
  hook: string,
  store: ZitadelBindableStore<S>,
): BoundResource<S> {
  requireHookContext(hook, getOwner() !== null);
  const binding = createResourceBinding(store);
  const [state, setState] = createStore<S>({ ...binding.initial });
  const link: { disconnect?: () => void } = {};
  onMount(() => {
    const update = (snapshot: S): void => {
      setState(reconcile<S, S>({ ...snapshot }));
    };
    link.disconnect = binding.connect(update);
    update(binding.snapshot());
  });
  onCleanup(() => {
    link.disconnect?.();
  });
  const result = { refresh: binding.refresh } as BoundResource<S>;
  for (const key of Object.keys(binding.initial) as (keyof S)[]) {
    Object.defineProperty(result, key, {
      enumerable: true,
      get: () => state[key],
    });
  }
  return result;
}
