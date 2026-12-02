import { derived, type Readable, readable } from "svelte/store";
import {
  type BindableStore,
  createResourceBinding,
  requireHookContext,
  type ZitadelResourceOptions,
} from "@zitadel/sdk-core/session";

type BoundResource<S> = S & {
  refresh: () => Promise<S>;
};

/**
 * Binds one resource store to Svelte, in the shape every hook of this SDK shares.
 *
 * Each hook is one call of it, so the hooks cannot drift apart. In order it runs the guard
 * (`requireHookContext`), looks the store up for the options as passed, builds the framework's
 * state from the store's initial snapshot, subscribes, takes `refresh` from the store, registers
 * the cleanup and returns the result. The readable subscribes when its first subscriber comes and
 * sets the current snapshot a microtask later, so the server render and hydration show the initial
 * snapshot; the returned store adds `refresh` to each value and to itself.
 *
 * @param hook - The hook's name, for the guard's message.
 * @param lookup - Returns the store for the options, such as `sessionStore`.
 * @param options - Which project and proxy path to read; they fall back to `configureZitadel`.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 * @throws Nothing from the guard, which does not apply in Svelte; the returned store removes its
 *   subscription when its last subscriber unsubscribes, as every Svelte store does.
 */
export function bindResource<S extends object>(
  hook: string,
  lookup: (options: ZitadelResourceOptions) => BindableStore<S>,
  options: ZitadelResourceOptions,
): Readable<BoundResource<S>> & { refresh: () => Promise<S> } {
  requireHookContext(hook);
  const binding = createResourceBinding(lookup, options);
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
