import type { BindableStore, ZitadelResourceOptions } from "./resource-store.js";

/**
 * The lifecycle every framework binding shares, so each binding is only glue around it.
 *
 * It looks the store up for the options when a binding connects, not when the hook is called, so a
 * store that was evicted while a component waited to mount is replaced by the one the others share.
 * `refresh` reads the store the binding is connected to, and falls back to a lookup when none is.
 *
 * @typeParam S - The snapshot of the resource.
 */
export interface ResourceBinding<S extends object> {
  /**
   * The snapshot a server renders and a hydration starts from.
   */
  readonly initial: S;
  /**
   * Returns the snapshot of the store that the options resolve to now.
   *
   * @returns The current snapshot.
   */
  snapshot(): S;
  /**
   * Looks the store up, subscribes the listener to its changes, and returns the function that
   * unsubscribes. The listener is not called on connect; call it yourself for the current snapshot.
   *
   * @param listener - Called with the snapshot after each change.
   * @returns The function that disconnects.
   */
  connect(listener: (snapshot: S) => void): () => void;
  /**
   * Reads the resource again through the connected store, or the store the options resolve to.
   *
   * @returns The snapshot of the newest read.
   */
  refresh(): Promise<S>;
}

/**
 * Creates the binding of one resource for a set of options.
 *
 * @param lookup - Returns the store for the options, such as `sessionStore`.
 * @param options - Which project and proxy path to read.
 * @returns The binding.
 */
export function createResourceBinding<S extends object>(
  lookup: (options: ZitadelResourceOptions) => BindableStore<S>,
  options: ZitadelResourceOptions,
): ResourceBinding<S> {
  const link: { store?: BindableStore<S> } = {};
  return {
    initial: lookup(options).getServerSnapshot(),
    snapshot: () => lookup(options).getSnapshot(),
    connect(listener) {
      const store = lookup(options);
      link.store = store;
      const unsubscribe = store.subscribe(() => {
        listener(store.getSnapshot());
      });
      return () => {
        link.store = undefined;
        unsubscribe();
      };
    },
    refresh: () => (link.store ?? lookup(options)).refresh(),
  };
}
