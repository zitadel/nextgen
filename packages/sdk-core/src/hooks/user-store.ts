import type { ZitadelClientSession } from "../middleware.js";
import type {
  ZitadelSessionError,
  ZitadelSessionSnapshot,
  ZitadelSessionStatus,
  ZitadelSessionStore,
  ZitadelSessionStoreOptions,
} from "./session-store.js";
import { sessionStore } from "./session-store.js";

/**
 * The signed-in user as a store holds it: the same answer as the session, without the flags that
 * only a session read needs.
 *
 * `user` is the client-safe identity of the signed-in user, or `null` when nobody is signed in or
 * the answer is not known yet. It never carries the session token.
 */
export interface ZitadelUserSnapshot {
  /**
   * Where the read stands. It has the same meaning as {@link ZitadelSessionSnapshot.status}.
   */
  readonly status: ZitadelSessionStatus;
  /**
   * The client-safe identity of the signed-in user, or `null`.
   */
  readonly user: Readonly<ZitadelClientSession> | null;
  /**
   * Why the latest read failed, or `null`.
   */
  readonly error: ZitadelSessionError | null;
  /**
   * Whether a read is running while an earlier answer is shown.
   */
  readonly isRefreshing: boolean;
}

/**
 * The user as a store, shared by everything that reads the same project through the same proxy path.
 *
 * It reads the session store and gives the user view of each snapshot. The view for a snapshot is
 * always the same object, so a framework binding does not re-render for an unchanged answer.
 */
export interface ZitadelUserStore {
  /**
   * Returns the current user snapshot.
   */
  getSnapshot: () => ZitadelUserSnapshot;
  /**
   * Returns the user snapshot to render on a server and to hydrate from.
   */
  getServerSnapshot: () => ZitadelUserSnapshot;
  /**
   * Listens for changes and returns the function that stops listening.
   *
   * @param listener - The function to call after each change.
   */
  subscribe: (listener: () => void) => () => void;
  /**
   * Reads the session again and resolves with the user snapshot of the newest read.
   */
  refresh: () => Promise<ZitadelUserSnapshot>;
  /**
   * Resolves with the first user snapshot that is not `loading`.
   */
  settled: () => Promise<ZitadelUserSnapshot>;
}

/**
 * One user store per session store, so every call for the same project returns the same object.
 */
const userStores = new WeakMap<ZitadelSessionStore, ZitadelUserStore>();

/**
 * Returns the shared user store for a project.
 *
 * It shares the read of {@link sessionStore}, so a page that uses both a session and a user causes
 * one request. The options and the fallbacks are the same as the session store's.
 *
 * @param options - Which project and proxy path to read.
 * @returns The user store for that project.
 */
export function userStore(options: ZitadelSessionStoreOptions = {}): ZitadelUserStore {
  const session: ZitadelSessionStore = sessionStore(options);
  let store = userStores.get(session);
  if (!store) {
    store = createUserStore(session);
    userStores.set(session, store);
  }
  return store;
}

/**
 * Creates the user view of one session store.
 *
 * @param session - The session store to view.
 * @returns The user store.
 */
function createUserStore(session: ZitadelSessionStore): ZitadelUserStore {
  const views = new WeakMap<ZitadelSessionSnapshot, ZitadelUserSnapshot>();
  const view = (snapshot: ZitadelSessionSnapshot): ZitadelUserSnapshot => {
    const cached = views.get(snapshot);
    if (cached) {
      return cached;
    }
    const next: ZitadelUserSnapshot = {
      status: snapshot.status,
      user: snapshot.session,
      error: snapshot.error,
      isRefreshing: snapshot.isRefreshing,
    };
    const frozen = Object.freeze(next);
    views.set(snapshot, frozen);
    return frozen;
  };
  return {
    getSnapshot: () => view(session.getSnapshot()),
    getServerSnapshot: () => view(session.getServerSnapshot()),
    subscribe: session.subscribe,
    refresh: async () => view(await session.refresh()),
    settled: async () => view(await session.settled()),
  };
}
