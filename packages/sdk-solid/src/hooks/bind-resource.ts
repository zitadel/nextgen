import { getOwner, onCleanup, onMount } from "solid-js";
import { createStore, reconcile } from "solid-js/store";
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
 * What a bound resource returns: a getter per snapshot field, and `refresh`.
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
 * Binds one resource store to Solid, in the shape every hook of this SDK shares.
 *
 * Each hook is one call of it, so the hooks cannot drift apart. In order it runs the guard
 * (`requireHookContext`), looks the store up for the options as passed, builds the framework's
 * state from the store's initial snapshot, subscribes, takes `refresh` from the store, registers
 * the cleanup and returns the result. Each snapshot field is a getter on the result, so a reader
 * tracks it by property access and must not destructure the result.
 *
 * @param hook - The hook's name, for the guard's message.
 * @param lookup - Returns the store for the options, such as `sessionStore`.
 * @param options - Which project and proxy path to read; they fall back to `configureZitadel`.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 * @throws {ZitadelRuntimeError} With the code `E_ZITADEL_HOOK_OUTSIDE_COMPONENT` when the hook
 *   runs where the framework cannot clean up after it.
 */
export function bindResource<S extends object>(
  hook: string,
  lookup: (options: ZitadelResourceOptions) => BindableStore<S>,
  options: ZitadelResourceOptions,
): BoundResource<S> {
  requireHookContext(hook, getOwner() !== null);
  const store = lookup(options);
  const initial = store.getServerSnapshot();
  const [snapshot, setSnapshot] = createStore<S>({ ...initial });
  let unsubscribe = (): void => {};
  onMount(() => {
    const update = (): void => {
      setSnapshot(reconcile<S, S>({ ...store.getSnapshot() }));
    };
    unsubscribe = store.subscribe(update);
    update();
  });
  const refresh = store.refresh;
  onCleanup(() => {
    unsubscribe();
  });
  const result = { refresh } as BoundResource<S>;
  for (const key of Object.keys(initial) as (keyof S)[]) {
    Object.defineProperty(result, key, {
      enumerable: true,
      get: () => snapshot[key],
    });
  }
  return result;
}
