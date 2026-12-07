import { atom, onMount, type ReadableAtom } from "nanostores";

/**
 * Where a resource stands: `loading` until the first answer, `ready` once it has data, and `error`
 * when the last read failed.
 */
export type ResourceStatus = "loading" | "ready" | "error";

/**
 * What a resource holds at one moment.
 *
 * @typeParam T - The data the read returns.
 */
export interface ResourceSnapshot<T> {
  /**
   * Where the resource stands.
   */
  status: ResourceStatus;
  /**
   * The newest answer, or `null` before the first one. A failed read keeps the last answer.
   */
  data: T | null;
  /**
   * The error of the last failed read, or `null`.
   */
  error: unknown;
}

/**
 * One resource instance: the state an app reads, and a way to read it again.
 *
 * @typeParam T - The data the read returns.
 */
export interface ResourceStore<T> {
  /**
   * The state. Subscribers hear every change, and the first subscriber starts the first read.
   */
  readonly $state: ReadableAtom<ResourceSnapshot<T>>;
  /**
   * Reads the resource again and resolves with the newest snapshot. It never rejects.
   */
  readonly refresh: () => Promise<ResourceSnapshot<T>>;
  /**
   * Returns the newest snapshot without starting a read. Reading it never starts the first read.
   */
  readonly get: () => ResourceSnapshot<T>;
}

/**
 * A resource factory: returns the store for a set of parameters, and reads every store it has built
 * again at once.
 *
 * @typeParam P - The parameters of the read.
 * @typeParam T - The data the read returns.
 */
export interface ResourceFactory<P, T> {
  (params?: P): ResourceStore<T>;
  /**
   * Reads every store this factory has built again. It never rejects.
   */
  readonly refreshCached: () => Promise<unknown>;
}

/**
 * Builds a resource: a function that returns one store per set of parameters, shared by every
 * caller with the same parameters.
 *
 * The store keeps its answer for the life of the page. It reads when something first subscribes,
 * and it reads again only on `refresh()`.
 *
 * @typeParam P - The parameters of the read.
 * @typeParam T - The data the read returns.
 * @param read - Runs the read for the given parameters and resolves with its data.
 * @returns A function that returns the store for the parameters it receives.
 */
export function defineResource<P, T>(read: (params: P) => Promise<T>): ResourceFactory<P, T> {
  const stores = new Map<string, ResourceStore<T>>();

  const factory = (params?: P): ResourceStore<T> => {
    const key = JSON.stringify(params ?? null);
    const existing = stores.get(key);
    if (existing) {
      return existing;
    }

    // `current` is read without `$state.get()`: nanostores starts the mount hook on a bare read,
    // which would start a second read on every first access.
    let current: ResourceSnapshot<T> = { status: "loading", data: null, error: null };
    const $state = atom<ResourceSnapshot<T>>(current);

    const publish = (next: ResourceSnapshot<T>): ResourceSnapshot<T> => {
      current = next;
      $state.set(next);
      return next;
    };

    const refresh = async (): Promise<ResourceSnapshot<T>> => {
      try {
        const data = await read(params as P);
        return publish({ status: "ready", data, error: null });
      } catch (error) {
        return publish({ status: "error", data: current.data, error });
      }
    };

    onMount($state, () => {
      void refresh();
    });

    const store: ResourceStore<T> = { $state, refresh, get: () => current };
    stores.set(key, store);
    return store;
  };

  factory.refreshCached = (): Promise<unknown> =>
    Promise.all([...stores.values()].map((store) => store.refresh()));

  return factory;
}
