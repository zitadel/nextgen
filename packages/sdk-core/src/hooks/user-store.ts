import type { ZitadelClientSession } from "../middleware.js";
import {
  createKeyedResource,
  createResourceStore,
  type ResourceStore,
  whenForgotten,
  type ZitadelResourceOptions,
} from "./resource-store.js";
import type { ZitadelSessionSnapshot, ZitadelSessionStore } from "./session-store.js";
import { hasSessionAnswer, retainsSessionAnswer, sessionStore } from "./session-store.js";

/**
 * The signed-in user as a store holds it: the same answer as the session, without the flags that
 * only a session read needs.
 *
 * `user` is the client-safe identity of the signed-in user, or `null` when nobody is signed in or
 * the answer is not known yet. It never carries the session token.
 */
export interface ZitadelUserSnapshot extends Omit<ZitadelSessionSnapshot, "session"> {
  /**
   * The client-safe identity of the signed-in user, or `null`.
   */
  readonly user: Readonly<ZitadelClientSession> | null;
}

/**
 * The user as a store, shared by everything that passes the same options.
 *
 * It is a resource store whose read takes the session store's snapshot, so it shares the session's
 * read and gives the user view of each snapshot. The view for a snapshot is always the same object,
 * so a framework binding does not re-render for an unchanged answer. A store reads again only on
 * {@link ZitadelUserStore.refresh}, and keeps its answer for 1000 ms after the last subscription,
 * refresh or wait lets go.
 */
export interface ZitadelUserStore extends ResourceStore<ZitadelUserSnapshot> {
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
   * It never calls the listener before it returns.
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
   *
   * An answer with the code `session.no_project` is read again, as for a subscriber.
   */
  settled: () => Promise<ZitadelUserSnapshot>;
}

/**
 * The user snapshot before any answer has arrived.
 */
const loading: ZitadelUserSnapshot = Object.freeze({
  status: "loading",
  user: null,
  error: null,
  isRefreshing: false,
});

/**
 * The store that a server gets: it reads nothing, keeps no state and renders `loading`.
 */
const serverStore: ZitadelUserStore = {
  getSnapshot: () => loading,
  getServerSnapshot: () => loading,
  subscribe: () => () => {},
  refresh: () => Promise.resolve(loading),
  settled: () => Promise.resolve(loading),
};

/**
 * Returns the user store for the options as passed.
 *
 * It is a resource of its own whose read takes the snapshot of {@link sessionStore} for the same
 * options, so a page that uses both a session and a user with the same options causes one request:
 * the user store's first read uses the session's answer when there is one and waits for the
 * session's read otherwise, and its refresh refreshes the session. While it is in use it follows
 * the session store, so a refresh of the session updates the user too.
 *
 * Each call resolves the project id and the proxy path from the options and `configureZitadel` at
 * that moment and keys the store on them, so `userStore()` and `userStore({ projectId })` share one
 * store when `projectId` is the configured one. A store created under an earlier key keeps working,
 * but is no longer returned for options that now resolve to another project. The project is read
 * per request, so a store created before `configureZitadel` runs reads the configured project once
 * it has run. A store reads again only on `refresh`: a change of the configuration does not restart
 * a store that holds an answer, and an answer with the code `session.no_project` is read again by
 * the next subscriber. Before it reads, the store shows the session store's answer when that store
 * already has one, so it shows no `loading` phase for an answer the page already holds. The options, the fallbacks and the lifetime are the session store's. On a server it
 * returns a store that stays `loading` and reads nothing.
 *
 * @param options - Which project and proxy path to read.
 * @returns The user store for those options.
 *
 * @example
 * ```ts
 * import { userStore } from "@zitadel/sdk-core/session";
 *
 * const store = userStore({ projectId: "296547382910273" });
 * const snapshot = await store.settled();
 * console.log(snapshot.user?.display);
 * ```
 */
export const userStore: (options?: ZitadelResourceOptions) => ZitadelUserStore =
  createKeyedResource<ZitadelUserStore>({
    server: serverStore,
    create: (options) => createUserStore(options),
  });

/**
 * Creates the user store over the session store of a set of options.
 *
 * The user store looks up its session store on first use and keeps it until that session store
 * forgets its answer with nothing holding it. The keyed resource then drops that session store, so
 * the next use looks up the one that {@link sessionStore} returns, which is the one a sign-out
 * reads.
 *
 * The user store is the resource store itself, with its `getSnapshot` replaced, so the keyed
 * resource can tell when it is held and drop it once it forgets its answer.
 *
 * @param options - The options whose session store the user store reads.
 * @returns The user store.
 */
function createUserStore(options: ZitadelResourceOptions): ZitadelUserStore {
  let bound: ZitadelSessionStore | undefined;
  const session = (): ZitadelSessionStore => {
    if (bound) {
      return bound;
    }
    const looked = sessionStore(options);
    bound = looked;
    whenForgotten(looked, () => {
      if (bound === looked) {
        bound = undefined;
      }
    });
    return looked;
  };
  const views = new WeakMap<ZitadelSessionSnapshot, ZitadelUserSnapshot>();
  const view = (snapshot: ZitadelSessionSnapshot): ZitadelUserSnapshot => {
    const cached = views.get(snapshot);
    if (cached) {
      return cached;
    }
    const next: ZitadelUserSnapshot = Object.freeze({
      status: snapshot.status,
      user: snapshot.session,
      error: snapshot.error,
      isRefreshing: snapshot.isRefreshing,
    });
    views.set(snapshot, next);
    return next;
  };
  /**
   * Publishes a view onto this store while it is active. Set when the store follows the session.
   */
  let publishFromSession: ((snapshot: ZitadelUserSnapshot) => void) | undefined;
  const store = createResourceStore<ZitadelUserSnapshot>({
    initial: loading,
    hasAnswer: hasSessionAnswer,
    retains: retainsSessionAnswer,
    read: (_previous, cause) => {
      // A read resolves with the session's live snapshot, not the one its promise carried: a refresh
      // that started meanwhile has already published a newer answer, which an older view must not replace.
      const live = (): ZitadelUserSnapshot => view(session().getSnapshot());
      if (cause === "refresh") {
        return session().refresh().then(live);
      }
      // A cached answer that the session may not keep, such as a read that found no project before
      // configureZitadel() ran, is read again through settled(), as a first subscriber would get it.
      const current = session().getSnapshot();
      if (current.status !== "loading" && retainsSessionAnswer(current)) {
        return view(current);
      }
      return session().settled().then(live);
    },
    follow: (publish) => {
      publishFromSession = publish;
      const followed = session();
      const unsubscribe = followed.subscribe(() => {
        publish(view(followed.getSnapshot()));
      });
      // Subscribing does not replay an answer that changed while nothing followed, so publish it now.
      publish(view(followed.getSnapshot()));
      return unsubscribe;
    },
  });
  const ownSnapshot = store.getSnapshot;
  const ownSettled = store.settled;
  return Object.assign(store, {
    settled: (): Promise<ZitadelUserSnapshot> => {
      // A store that no longer follows the session may hold an answer that the session has changed
      // since. Reconcile with the session's cached snapshot first; this makes no request.
      const current = session().getSnapshot();
      if (ownSnapshot().status !== "loading" && current.status !== "loading") {
        publishFromSession?.(view(current));
      }
      return ownSettled();
    },
    getSnapshot: (): ZitadelUserSnapshot => {
      const own = ownSnapshot();
      if (own.status !== "loading") {
        return own;
      }
      const current = session().getSnapshot();
      return current.status === "loading" ? own : view(current);
    },
  });
}
