import { derived, type Readable, readable } from "svelte/store";
import {
  type ZitadelBindableStore,
  createResourceBinding,
  requireHookContext,
} from "@zitadel/sdk-core/session";

type BoundResource<S> = S & {
  refresh: () => Promise<S>;
};

/**
 * Binds one store to Svelte: a readable of the snapshot, with `refresh` on each value.
 *
 * @param hook - The hook's name, for the guard's message.
 * @param store - The store to bind, such as `sessionStore()`.
 * @returns A readable of the snapshot and `refresh`.
 */
export function bindResource<S extends object>(
  hook: string,
  store: ZitadelBindableStore<S>,
): Readable<BoundResource<S>> & { refresh: () => Promise<S> } {
  requireHookContext(hook);
  const binding = createResourceBinding(store);
  const state = readable<S>(binding.initial, (set) => {
    const link = { active: true };
    const disconnect = binding.connect(set);
    queueMicrotask(() => {
      if (link.active) {
        set(binding.snapshot());
      }
    });
    return () => {
      link.active = false;
      disconnect();
    };
  });
  const { subscribe } = derived<Readable<S>, BoundResource<S>>(
    state,
    (snapshot) => ({ ...snapshot, refresh: binding.refresh }),
    { ...binding.initial, refresh: binding.refresh },
  );
  return { subscribe, refresh: binding.refresh };
}
