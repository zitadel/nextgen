/**
 * A store a binding reads: a snapshot, a server snapshot for hydration, subscriptions and a refresh.
 *
 * @typeParam S - The snapshot of the resource.
 * @internal
 */
export interface ZitadelBindableStore<S> {
  /**
   * Returns the current snapshot. It returns the same object until the snapshot changes.
   */
  getSnapshot: () => S;
  /**
   * Returns the snapshot to render on a server and to hydrate from.
   */
  getServerSnapshot: () => S;
  /**
   * Listens for snapshot changes and returns the function that stops listening.
   *
   * @param listener - Called after each change.
   */
  subscribe: (listener: () => void) => () => void;
  /**
   * Reads the resource again and resolves with the newest snapshot. It never rejects.
   */
  refresh: () => Promise<S>;
}

/**
 * The lifecycle every framework binding shares, so each binding is only glue around it.
 *
 * `connect` subscribes to the store, and `refresh` reads the store. A store has one answer for the
 * page, so there is nothing to look up.
 *
 * @typeParam S - The snapshot of the resource.
 * @internal
 */
export interface ZitadelResourceBinding<S extends object> {
  /**
   * The snapshot a server renders and a hydration starts from.
   */
  readonly initial: S;
  /**
   * Returns the store's current snapshot.
   *
   * @returns The current snapshot.
   */
  snapshot(): S;
  /**
   * Subscribes the listener to the store's changes and returns the function that unsubscribes. The
   * listener is not called on connect; call it yourself for the current snapshot.
   *
   * @param listener - Called with the snapshot after each change.
   * @returns The function that disconnects.
   */
  connect(listener: (snapshot: S) => void): () => void;
  /**
   * Reads the resource again and resolves with the newest snapshot.
   *
   * @returns The snapshot of the newest read.
   */
  refresh(): Promise<S>;
}

/**
 * Creates the binding of one store.
 *
 * @param store - The store, such as `sessionStore()`.
 * @returns The binding.
 * @internal
 */
export function createResourceBinding<S extends object>(
  store: ZitadelBindableStore<S>,
): ZitadelResourceBinding<S> {
  return {
    initial: store.getServerSnapshot(),
    snapshot: () => store.getSnapshot(),
    connect(listener) {
      return store.subscribe(() => {
        listener(store.getSnapshot());
      });
    },
    refresh: () => store.refresh(),
  };
}
