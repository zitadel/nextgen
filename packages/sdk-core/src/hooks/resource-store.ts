/**
 * What every resource snapshot carries besides its own answer.
 *
 * `isRefreshing` is `true` while a read runs over an earlier answer, and `false` otherwise.
 */
export interface ResourceSnapshot {
  readonly isRefreshing: boolean;
}

/**
 * One resource read, shared by everything that subscribes to it.
 *
 * It follows the contract of an external store, so a framework binds its reactivity to
 * `subscribe` and `getSnapshot`, and uses `getServerSnapshot` for what a server renders and what
 * hydration starts from.
 */
export interface ResourceStore<S extends ResourceSnapshot> {
  /**
   * Returns the current snapshot.
   *
   * It returns the same object until the snapshot changes.
   */
  getSnapshot: () => S;
  /**
   * Returns the snapshot to render on a server and to hydrate from: always the initial snapshot.
   */
  getServerSnapshot: () => S;
  /**
   * Listens for snapshot changes and returns the function that stops listening.
   *
   * The first subscriber starts the read. When the last one leaves, the read is forgotten one
   * microtask later, so a later subscriber reads again, while a subscriber that leaves and comes
   * straight back keeps the read instead of starting another.
   *
   * @param listener - The function to call after each change.
   */
  subscribe: (listener: () => void) => () => void;
  /**
   * Reads the resource again.
   *
   * It resolves with the snapshot of the newest read, and never rejects.
   */
  refresh: () => Promise<S>;
  /**
   * Resolves with the first snapshot that has an answer.
   *
   * It never rejects. On a server it resolves at once with the initial snapshot.
   */
  settled: () => Promise<S>;
}

/**
 * What a resource store needs to know about its resource.
 */
export interface ResourceStoreOptions<S extends ResourceSnapshot> {
  /**
   * The snapshot before any answer has arrived. It is also what a server renders.
   */
  initial: S;
  /**
   * Tells whether a snapshot holds an answer, which ends the initial `loading` period.
   *
   * @param snapshot - The snapshot to check.
   * @returns Whether the snapshot holds an answer.
   */
  hasAnswer: (snapshot: S) => boolean;
  /**
   * Reads the resource and returns the snapshot that the read leads to.
   *
   * It must never reject: a failed read returns a snapshot that reports the failure.
   *
   * @param previous - The snapshot before the read, so a failed read can keep the last answer.
   * @returns The snapshot of the read.
   */
  read: (previous: S) => Promise<S>;
}

/**
 * The shared state of one read, kept while anything listens to it.
 */
type Entry<S extends ResourceSnapshot> = {
  snapshot: S;
  listeners: Set<() => void>;
  /**
   * Counts reads, so an answer that a later read overtook is dropped.
   */
  generation: number;
  /**
   * Resolves with the snapshot of the newest read.
   */
  latest: Promise<S>;
};

/**
 * Creates a store for one resource.
 *
 * The store holds one shared read at a time. Concurrent refreshes resolve with the newest answer,
 * and the listeners are notified once per change. A listener that throws neither stops the others
 * nor rejects the read that published, because {@link ResourceStore.refresh} never rejects: the
 * failure is reported to the console and the read carries on.
 *
 * @param options - What the resource reads and when it has an answer.
 * @returns The store.
 */
export function createResourceStore<S extends ResourceSnapshot>(
  options: ResourceStoreOptions<S>,
): ResourceStore<S> {
  const { initial, hasAnswer, read: readOnce } = options;
  let current: Entry<S> | undefined;

  function publish(entry: Entry<S>, snapshot: S): void {
    entry.snapshot = Object.freeze(snapshot) as S;
    for (const listener of entry.listeners) {
      try {
        listener();
      } catch (error) {
        console.error(error);
      }
    }
  }

  function read(entry: Entry<S>): Promise<S> {
    const generation = ++entry.generation;
    if (hasAnswer(entry.snapshot) && !entry.snapshot.isRefreshing) {
      publish(entry, { ...entry.snapshot, isRefreshing: true });
    }
    const answer = readOnce(entry.snapshot).then((snapshot) => {
      if (generation !== entry.generation) {
        return entry.latest;
      }
      publish(entry, snapshot);
      return snapshot;
    });
    entry.latest = answer;
    return answer;
  }

  function ensureEntry(): Entry<S> {
    if (!current) {
      current = {
        snapshot: initial,
        listeners: new Set(),
        generation: 0,
        latest: Promise.resolve(initial),
      };
      read(current);
    }
    return current;
  }

  function dropWhenUnused(entry: Entry<S>): void {
    queueMicrotask(() => {
      if (entry.listeners.size === 0 && current === entry) {
        current = undefined;
      }
    });
  }

  /**
   * Releases the entry once its answer settles, if nobody listens by then. A failed answer is
   * handled here too, so the background chain never leaves a rejection unhandled; the caller that
   * awaits the answer still receives the rejection.
   */
  function releaseWhenSettled(entry: Entry<S>, answer: Promise<S>): void {
    const release = (): void => {
      if (entry.listeners.size === 0) {
        dropWhenUnused(entry);
      }
    };
    void answer.then(release, release);
  }

  return {
    getSnapshot: () => current?.snapshot ?? initial,
    getServerSnapshot: () => initial,
    subscribe(listener) {
      const entry = ensureEntry();
      entry.listeners.add(listener);
      return () => {
        entry.listeners.delete(listener);
        if (entry.listeners.size === 0) {
          dropWhenUnused(entry);
        }
      };
    },
    refresh() {
      const existing = current;
      const entry = existing ?? ensureEntry();
      const answer = existing ? read(entry) : entry.latest;
      releaseWhenSettled(entry, answer);
      return answer;
    },
    settled() {
      const entry = ensureEntry();
      const answer = hasAnswer(entry.snapshot) ? Promise.resolve(entry.snapshot) : entry.latest;
      releaseWhenSettled(entry, answer);
      return answer;
    },
  };
}
