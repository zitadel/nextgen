import {
  handOver,
  sessionStore,
  userView,
  type ZitadelSessionStore,
  type ZitadelUserSnapshot,
} from "./session-store.js";

/**
 * The page's user, as the store holds it: the session's answer with the user in place of the
 * session. It is the same read, so a page that uses the session and the user makes one request.
 */
export interface ZitadelUserStore {
  /**
   * Returns the current snapshot. The same object is returned until the snapshot changes.
   *
   * @returns The current snapshot.
   */
  readonly getSnapshot: () => ZitadelUserSnapshot;
  /**
   * Returns the snapshot to render on a server and to hydrate from: always `loading`.
   *
   * @returns The `loading` snapshot.
   */
  readonly getServerSnapshot: () => ZitadelUserSnapshot;
  /**
   * Calls the listener at once with the current snapshot, then after each change, as a Svelte store
   * does, and returns the function that stops listening.
   *
   * @param listener - Called with the snapshot after each change.
   * @returns The function that stops listening.
   */
  readonly subscribe: (listener: (snapshot: ZitadelUserSnapshot) => void) => () => void;
  /**
   * Reads the session again and resolves with the user snapshot of the newest read. It never rejects.
   *
   * @returns The user snapshot of the newest read.
   */
  readonly refresh: () => Promise<ZitadelUserSnapshot>;
  /**
   * Resolves with the newest answer once no read is running, reading one if needed. It never rejects.
   *
   * @returns The newest user snapshot.
   */
  readonly settled: () => Promise<ZitadelUserSnapshot>;
}

/**
 * The user view of the session's `loading` snapshot. It is the object `getSnapshot()` returns before any
 * read, so a hydrating render and the first client render see the same snapshot and do not render twice.
 */
const loading: ZitadelUserSnapshot = userView(sessionStore().getServerSnapshot());

/**
 * The store that a server gets: it reads nothing, keeps no state and renders `loading`.
 */
const serverStore: ZitadelUserStore = {
  getSnapshot: () => loading,
  getServerSnapshot: () => loading,
  subscribe: (listener) => {
    handOver(listener, loading);
    return () => {};
  },
  refresh: () => Promise.resolve(loading),
  settled: () => Promise.resolve(loading),
};

/**
 * Builds the user view of a session store: the same reads, with the user in place of the session.
 * The page's user store is the view of the page's session store; a test builds the view of a session
 * store of its own.
 *
 * @param session - The session store to view.
 * @returns A browser user store.
 *
 * @internal
 *
 * @example
 * ```ts
 * import { createSessionStore, createUserStore } from "@zitadel/sdk-core/session";
 *
 * const user = createUserStore(
 *   createSessionStore({
 *     config: () => ({ projectId: "my-project", proxyPath: "/__nextgen" }),
 *     events: new EventTarget(),
 *   }),
 * );
 * ```
 */
export function createUserStore(session: ZitadelSessionStore): ZitadelUserStore {
  return {
    getSnapshot: () => userView(session.getSnapshot()),
    getServerSnapshot: () => loading,
    subscribe: (listener) => {
      return session.subscribe((snapshot) => {
        listener(userView(snapshot));
      });
    },
    refresh: async () => {
      return userView(await session.refresh());
    },
    settled: async () => {
      return userView(await session.settled());
    },
  };
}

/**
 * The page's one browser user store, built the first time a browser asks for it.
 */
const page: { store?: ZitadelUserStore } = {};

/**
 * The page's user store. Components share it: every call returns the same store.
 *
 * On a server, and in a runtime with no `document` such as React Native, it returns a store that
 * reads nothing and stays `loading`.
 *
 * @returns The user store.
 *
 * @example
 * ```ts
 * import { userStore } from "@zitadel/sdk-core/session";
 *
 * const store = userStore();
 * const unsubscribe = store.subscribe((snapshot) => {
 *   console.log(snapshot.user?.display);
 * });
 * unsubscribe();
 * ```
 */
export function userStore(): ZitadelUserStore {
  if (typeof window === "undefined" || typeof document === "undefined") {
    return serverStore;
  }
  page.store ??= createUserStore(sessionStore());
  return page.store;
}
