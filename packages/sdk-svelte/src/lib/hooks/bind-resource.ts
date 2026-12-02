import { derived, type Readable, readable } from "svelte/store";
import {
  type BindableStore,
  type ZitadelResourceOptions,
  requireHookContext,
} from "@zitadel/sdk-core/session";

/**
 * What a bound resource returns: each snapshot field as a plain value of the store's value, and
 * `refresh`.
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
  const initial = lookup(options).getServerSnapshot();
  /**
   * The store the readable subscribes to, while it has subscribers. `refresh` reads that store, so a
   * configuration change after a subscription cannot send the refresh to a different handle.
   */
  let subscribed: BindableStore<S> | undefined;
  const state = readable<S>(initial, (set) => {
    // Look the store up when the first subscriber comes, not when the hook is called: core forgets
    // an unheld store after its retention window, and a store looked up earlier would no longer be
    // the one that other hooks of the same project share.
    const store = lookup(options);
    subscribed = store;
    let active = true;
    const update = (): void => {
      set(store.getSnapshot());
    };
    const unsubscribe = store.subscribe(update);
    queueMicrotask(() => {
      if (active) {
        update();
      }
    });
    return () => {
      active = false;
      subscribed = undefined;
      unsubscribe();
    };
  });
  const refresh = (): Promise<S> => (subscribed ?? lookup(options)).refresh();
  const { subscribe } = derived<Readable<S>, BoundResource<S>>(
    state,
    (snapshot) => ({ ...snapshot, refresh }),
    { ...initial, refresh },
  );
  return { subscribe, refresh };
}
