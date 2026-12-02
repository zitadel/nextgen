import { getOwner, onCleanup, onMount } from "solid-js";
import { createStore, reconcile } from "solid-js/store";
import {
  type BindableStore,
  type ZitadelResourceOptions,
  requireHookContext,
} from "@zitadel/sdk-core/session";

/**
 * What a bound resource returns: each snapshot field as a getter, and `refresh`.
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
 * the cleanup and returns the result. It subscribes on mount, so the server render and hydration
 * show the initial snapshot. Each snapshot field is a getter on the result, so a reader tracks it
 * by property access and must not destructure the result.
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
  const initial = lookup(options).getServerSnapshot();
  const [state, setState] = createStore<S>({ ...initial });
  let unsubscribe = (): void => {};
  /**
   * The store this owner subscribes to, found when it mounts, so a store evicted before the mount is
   * replaced by the one the other owners share.
   */
  let subscribed: BindableStore<S> | undefined;
  onMount(() => {
    const store = lookup(options);
    subscribed = store;
    const update = (): void => {
      setState(reconcile<S, S>({ ...store.getSnapshot() }));
    };
    unsubscribe = store.subscribe(update);
    update();
  });
  const refresh = (): Promise<S> => (subscribed ?? lookup(options)).refresh();
  onCleanup(() => {
    subscribed = undefined;
    unsubscribe();
  });
  const result = { refresh } as BoundResource<S>;
  for (const key of Object.keys(initial) as (keyof S)[]) {
    Object.defineProperty(result, key, {
      enumerable: true,
      get: () => state[key],
    });
  }
  return result;
}
