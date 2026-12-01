import { derived, type Readable, readable } from "svelte/store";
import { type ZitadelResourceOptions, requireHookContext } from "@zitadel/sdk-core/session";

/**
 * The part of a resource store that a hook binds to.
 *
 * @typeParam S - The snapshot of the resource.
 */
interface BindableStore<S> {
  /**
   * Returns the current snapshot.
   */
  getSnapshot: () => S;
  /**
   * Returns the snapshot to render on a server and to hydrate from.
   */
  getServerSnapshot: () => S;
  /**
   * Listens for snapshot changes and returns the function that stops listening.
   */
  subscribe: (listener: () => void) => () => void;
  /**
   * Reads the resource again and resolves with the snapshot of the newest read.
   */
  refresh: () => Promise<S>;
}

/**
 * What a bound resource holds: the snapshot's fields and `refresh`.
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
 * the cleanup and returns the result. The readable holds the snapshot, and the returned store adds
 * `refresh` to each value and to itself.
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
  const store = lookup(options);
  const initial = store.getServerSnapshot();
  const state = readable<S>(initial, (set) => {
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
      unsubscribe();
    };
  });
  const refresh = store.refresh;
  const { subscribe } = derived<Readable<S>, BoundResource<S>>(
    state,
    (snapshot) => ({ ...snapshot, refresh }),
    { ...initial, refresh },
  );
  return { subscribe, refresh };
}
