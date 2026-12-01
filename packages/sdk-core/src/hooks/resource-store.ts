import { atom, onMount } from "nanostores";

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
   * The first subscriber starts the read. Each call adds one subscription, even for a function
   * that already listens, and its returned function removes only that one. When the last one
   * leaves, the answer stays for 1000 ms and is then forgotten, so a later subscriber reads again,
   * while a subscriber that comes back within that time keeps the read instead of starting another.
   *
   * @param listener - The function to call after each change.
   */
  subscribe: (listener: () => void) => () => void;
  /**
   * Reads the resource again.
   *
   * It resolves with the snapshot of the newest read, and never rejects. Without subscribers, the
   * answer stays for 1000 ms after it arrives and is then forgotten.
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
 * Creates a store for one resource.
 *
 * The store keeps its snapshot in a nanostores atom and holds one shared read at a time.
 * Concurrent refreshes resolve with the newest answer, and the listeners are notified once per
 * change. A listener that throws neither stops the others nor rejects the read that published,
 * because {@link ResourceStore.refresh} never rejects: the failure is reported to the console and
 * the read carries on.
 *
 * The atom mounts on its first listener, which starts the read. When the last listener leaves,
 * the atom keeps its answer for nanostores' `STORE_UNMOUNT_DELAY` and then clears it, unless a
 * listener came back in the meantime. A refresh or a wait without listeners holds the atom while
 * it reads, so its answer stays for the same delay.
 *
 * @param options - What the resource reads and when it has an answer.
 * @returns The store.
 */
export function createResourceStore<S extends ResourceSnapshot>(
  options: ResourceStoreOptions<S>,
): ResourceStore<S> {
  const { initial, hasAnswer, read: readOnce } = options;
  const $snapshot = atom<S>(initial);
  let mounted = false;
  /**
   * Counts reads, so an answer that a later read overtook, or that arrives after the atom
   * cleared, is dropped.
   */
  let generation = 0;
  /**
   * Resolves with the snapshot of the newest read.
   */
  let latest: Promise<S> = Promise.resolve(initial);

  function publish(snapshot: S): void {
    $snapshot.set(Object.freeze(snapshot) as S);
  }

  function read(): Promise<S> {
    const reading = ++generation;
    const previous = $snapshot.value;
    if (hasAnswer(previous) && !previous.isRefreshing) {
      publish({ ...previous, isRefreshing: true });
    }
    const answer = readOnce($snapshot.value).then((snapshot) => {
      if (reading !== generation) {
        return latest;
      }
      publish(snapshot);
      return snapshot;
    });
    latest = answer;
    return answer;
  }

  /**
   * Keeps the atom mounted until an answer settles, then lets it go. A failed answer is handled
   * here too, so the background chain never leaves a rejection unhandled; the caller that awaits
   * the answer still receives the rejection.
   *
   * @param answer - Starts or picks the read to wait for, once the atom is held.
   * @returns The answer.
   */
  function holdUntilSettled(answer: () => Promise<S>): Promise<S> {
    const release = $snapshot.listen(() => {});
    const settling = answer();
    void settling.then(release, release);
    return settling;
  }

  onMount($snapshot, () => {
    mounted = true;
    read();
    return () => {
      mounted = false;
      generation++;
      latest = Promise.resolve(initial);
      $snapshot.set(initial);
    };
  });

  return {
    getSnapshot: () => $snapshot.value,
    getServerSnapshot: () => initial,
    subscribe(listener) {
      return $snapshot.listen(() => {
        try {
          listener();
        } catch (error) {
          console.error(error);
        }
      });
    },
    refresh() {
      const wasMounted = mounted;
      return holdUntilSettled(() => {
        return wasMounted ? read() : latest;
      });
    },
    settled() {
      const snapshot = $snapshot.value;
      if (hasAnswer(snapshot)) {
        return Promise.resolve(snapshot);
      }
      return holdUntilSettled(() => {
        return latest;
      });
    },
  };
}
