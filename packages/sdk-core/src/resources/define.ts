import { ApiError } from "@zitadel/api/runtime/fetch";
import { atom, onMount, type ReadableAtom } from "nanostores";

/**
 * Where a resource stands: `loading` until the first answer, `ready` once it has data, and `error`
 * when the last read failed.
 */
export type ZitadelResourceStatus = "loading" | "ready" | "error";

/**
 * What a resource holds at one moment.
 *
 * @typeParam T - The data the read returns.
 */
export interface ZitadelResourceSnapshot<T> {
  /**
   * Where the resource stands.
   */
  status: ZitadelResourceStatus;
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
 * `Store` sits outside the closed suffix list of ADR 090 on purpose: it matches `ZitadelBindableStore`,
 * the name the framework bindings already use for the same kind of object.
 *
 * @typeParam T - The data the read returns.
 */
export interface ZitadelResourceStore<T> {
  /**
   * The state. Subscribers hear every change, and the first subscriber starts the first read.
   */
  readonly $state: ReadableAtom<ZitadelResourceSnapshot<T>>;
  /**
   * Reads the resource again and resolves with the newest snapshot. It never rejects.
   */
  readonly refresh: () => Promise<ZitadelResourceSnapshot<T>>;
  /**
   * Returns the newest snapshot without starting a read. Reading it never starts the first read.
   */
  readonly get: () => ZitadelResourceSnapshot<T>;
}

/**
 * A resource factory: returns the store for a set of parameters, and reads every store it has built
 * again at once.
 *
 * `Factory` sits outside the closed suffix list of ADR 090 on purpose: the value is a function that
 * builds stores, and no other suffix names that.
 *
 * @typeParam P - The parameters of the read.
 * @typeParam T - The data the read returns.
 */
export interface ZitadelResourceFactory<P, T> {
  (params?: P): ZitadelResourceStore<T>;
  /**
   * Reads every store this factory has built again. It never rejects.
   */
  readonly refreshCached: () => Promise<unknown>;
}

/**
 * Whether a failed read means nobody is signed in. A store then drops its answer, so the previous
 * person's data does not stay on the page after a sign-out.
 *
 * @param error - The error the read rejected with.
 * @returns `true` when the server answered 401.
 */
function signedOut(error: unknown): boolean {
  return error instanceof ApiError && error.status === 401;
}

/**
 * Serializes parameters with their object keys sorted, so `{ a, b }` and `{ b, a }` share one store.
 *
 * @param params - The parameters of the read, or `undefined` for none.
 * @returns The key that identifies the store for these parameters.
 */
function stableKey(params: unknown): string {
  return JSON.stringify(params ?? null, (_key, value: unknown) => {
    if (value === null || typeof value !== "object" || Array.isArray(value)) {
      return value;
    }
    return Object.fromEntries(
      Object.keys(value)
        .sort()
        .map((name) => [name, (value as Record<string, unknown>)[name]]),
    );
  });
}

/**
 * Builds a resource: a function that returns one store per set of parameters, shared by every
 * caller with the same parameters.
 *
 * The store keeps its answer for the life of the page. It reads when something first subscribes, when it gains
 * a subscriber again after its last one left, and on `refresh()`. Only the newest read publishes.
 *
 * @typeParam P - The parameters of the read.
 * @typeParam T - The data the read returns.
 * @param read - Runs the read for the given parameters and resolves with its data.
 * @returns A function that returns the store for the parameters it receives.
 */
export function defineResource<P, T>(
  read: (params: P) => Promise<T>,
): ZitadelResourceFactory<P, T> {
  const stores = new Map<string, ZitadelResourceStore<T>>();

  const factory = (params?: P): ZitadelResourceStore<T> => {
    const key = stableKey(params);
    const existing = stores.get(key);
    if (existing) {
      return existing;
    }

    // `current` is read without `$state.get()`: nanostores starts the mount hook on a bare read,
    // which would start a second read on every first access.
    let current: ZitadelResourceSnapshot<T> = { status: "loading", data: null, error: null };
    const $state = atom<ZitadelResourceSnapshot<T>>(current);

    const publish = (next: ZitadelResourceSnapshot<T>): ZitadelResourceSnapshot<T> => {
      current = next;
      $state.set(next);
      return next;
    };

    // Each read takes a number. Only the newest read may publish, so a slow read that started before a
    // later one cannot overwrite the newer answer when it resolves.
    // A replaced read resolves with the newest read's answer, so every caller of `refresh()` gets the
    // answer the store ends up holding.
    let latest = 0;
    let newest: Promise<ZitadelResourceSnapshot<T>> = Promise.resolve(current);

    const refresh = (): Promise<ZitadelResourceSnapshot<T>> => {
      const ticket = ++latest;
      const attempt = (async (): Promise<void> => {
        try {
          const data = await read(params as P);
          if (ticket === latest) {
            publish({ status: "ready", data, error: null });
          }
        } catch (error) {
          if (ticket === latest) {
            publish({ status: "error", data: signedOut(error) ? null : current.data, error });
          }
        }
      })();
      const answer = attempt.then(() => (ticket === latest ? current : newest));
      newest = answer;
      return answer;
    };

    onMount($state, () => {
      void refresh();
    });

    const store: ZitadelResourceStore<T> = { $state, refresh, get: () => current };
    stores.set(key, store);
    return store;
  };

  factory.refreshCached = (): Promise<unknown> =>
    Promise.all([...stores.values()].map((store) => store.refresh()));

  return factory;
}
