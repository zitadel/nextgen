import { apiBaseUrl } from "@zitadel/api/runtime/base-url";

import type { ZitadelClientSession } from "../middleware.js";
import { getSession } from "../session-read.js";
import {
  createKeyedResource,
  createResourceStore,
  keepLastAnswer,
  resolveResourceProject,
  type ResourceStore,
  type ZitadelResourceOptions,
} from "./resource-store.js";

/**
 * Where the session stands.
 *
 * The `authenticated` and `unauthenticated` values are the last answer of the server. The `loading`
 * value means no answer has arrived yet. The `error` value is the answer of a read that failed or
 * could not be made. It is unknown and never signed out, so do not redirect a user to the sign-in
 * page on it; a later successful read replaces it.
 *
 * The server may add values, so handle an unknown one with a default branch.
 */
export type ZitadelSessionStatus = "loading" | "authenticated" | "unauthenticated" | "error";

/**
 * Why a read gave no answer.
 *
 * The `session.no_project` code means that no project id is known, because none was passed and
 * `configureZitadel` has not run; it is a misconfiguration. The `session.read_failed` code means
 * that the server answered something other than a session or a signed-out answer, for example
 * through a misrouted proxy or an unreachable backend, or that the read could not be made, for
 * example because an option such as `proxyPath` is not a string.
 *
 * The server may add codes, so handle an unknown one with a default branch.
 */
export type ZitadelSessionErrorCode = "session.no_project" | "session.read_failed";

/**
 * A failed read, as plain data.
 *
 * It is plain data so that a framework can serialize it, for example into a server-rendered page.
 */
export interface ZitadelSessionError {
  /**
   * A stable code to branch on.
   */
  readonly code: ZitadelSessionErrorCode;
  /**
   * A human-readable description of the failure.
   *
   * The text is meant for logs and can change between versions, so do not branch on it.
   */
  readonly message: string;
}

/**
 * The session as a store holds it: flat plain data, so that a framework can serialize it.
 *
 * The status and the session are the last answer that the server gave. A refresh keeps them while
 * it runs and sets {@link ZitadelSessionSnapshot.isRefreshing}. A refresh that fails keeps them too and
 * reports the failure in {@link ZitadelSessionSnapshot.error}, so signed-in chrome does not disappear on
 * a transient failure. The error clears on the next successful read.
 */
export interface ZitadelSessionSnapshot {
  /**
   * Where the read stands.
   *
   * It is `loading` until the first answer, then the last answer that the server gave. On a server
   * and during hydration it is always `loading`, so the first client render matches the server
   * markup.
   */
  readonly status: ZitadelSessionStatus;
  /**
   * The client-safe identity of the signed-in user.
   *
   * It is `null` unless {@link ZitadelSessionSnapshot.status} is `authenticated`. It never carries the
   * session token.
   */
  readonly session: Readonly<ZitadelClientSession> | null;
  /**
   * Why the latest read failed.
   *
   * It is `null` when the latest read succeeded. A failed refresh sets it while the earlier answer
   * stays in {@link ZitadelSessionSnapshot.status} and {@link ZitadelSessionSnapshot.session}.
   */
  readonly error: ZitadelSessionError | null;
  /**
   * Whether a read is running while an earlier answer is shown.
   *
   * Use it to show a subtle busy state without hiding the signed-in chrome. It is `false` during
   * the first read, where the status is `loading`.
   */
  readonly isRefreshing: boolean;
}

/**
 * Which session a store reads.
 *
 * It is `ZitadelResourceOptions`: the project props of the widgets, each falling back to
 * what `configureZitadel` configured on the page.
 *
 * @example
 * ```ts
 * const options: ZitadelSessionStoreOptions = { projectId: "296547382910273" };
 * ```
 */
export type ZitadelSessionStoreOptions = ZitadelResourceOptions;

/**
 * One session read, shared by everything on the page that passes the same options.
 *
 * It follows the contract of an external store, so a framework SDK binds its reactivity to
 * {@link ZitadelSessionStore.subscribe} and {@link ZitadelSessionStore.getSnapshot}, and uses
 * {@link ZitadelSessionStore.getServerSnapshot} for what a server renders and what hydration starts from.
 * Handles are keyed on the project id that the options resolve to when the handle is looked up, and
 * the project is read again per request. Sharing the handle means that a header, a menu and a
 * guard that resolve to the same project cause one request and not three.
 *
 * A handle that holds an answer reads again only on {@link ZitadelSessionStore.refresh}. A change of
 * the configuration that `configureZitadel` set up does not restart a mounted handle: it keeps its
 * answer until the next refresh, which reads the newly configured project. A handle that holds no
 * answer the store may keep, such as `session.no_project`, is read again by the next subscriber or
 * wait.
 */
export interface ZitadelSessionStore extends ResourceStore<ZitadelSessionSnapshot> {
  /**
   * Returns the current snapshot.
   *
   * It returns the same object until the snapshot changes, which an external-store binding needs to
   * avoid endless re-renders.
   */
  getSnapshot: () => ZitadelSessionSnapshot;
  /**
   * Returns the snapshot to render on a server and to hydrate from.
   *
   * It is always the `loading` snapshot, so the first client render matches the server markup.
   */
  getServerSnapshot: () => ZitadelSessionSnapshot;
  /**
   * Listens for snapshot changes and returns the function that stops listening.
   *
   * It never calls the listener before it returns. The first subscriber starts the read. Each call adds one subscription, even for a function
   * that already listens, and its returned function removes only that one. The answer stays for
   * 1000 ms after the last subscription ends and is then forgotten, so a later subscriber reads
   * again. A subscriber that comes back within that time, as in the simulated remount of React
   * StrictMode or a route change, keeps the read instead of starting another, and the 1000 ms
   * start again when it leaves. An answer with the code `session.no_project` is the exception: the
   * next subscriber reads again, so a component mounted after `configureZitadel` runs gets the
   * configured project's answer.
   *
   * @param listener - The function to call after each change.
   */
  subscribe: (listener: () => void) => () => void;
  /**
   * Reads the session again.
   *
   * It resolves with the snapshot of the newest read, including one that started after this call,
   * and never rejects: a failed read resolves with a snapshot whose error is set. Call it after
   * your code changes the session, for example from a sign-out handler, to update every component
   * that uses the same handle without a page load. It is also the only way a handle that holds an
   * answer reads a project configured after that answer arrived. Without subscribers, the
   * answer stays for 1000 ms after the read finishes and is then forgotten. A sign-out in the same
   * page does not clear the cached answer, so call it after signing out.
   */
  refresh: () => Promise<ZitadelSessionSnapshot>;
  /**
   * Resolves with the first snapshot that is not `loading`.
   *
   * Use it in a route guard or a loader that waits for an answer without subscribing. It never
   * rejects. An answer with the code `session.no_project` is read again, as for a subscriber, so a
   * wait after `configureZitadel` runs gets the configured project's answer. On a server it
   * resolves at once with the `loading` snapshot, so do not guard routes with it during server
   * rendering.
   */
  settled: () => Promise<ZitadelSessionSnapshot>;
}

/**
 * The snapshot before any answer has arrived.
 */
const loading: ZitadelSessionSnapshot = Object.freeze({
  status: "loading",
  session: null,
  error: null,
  isRefreshing: false,
});

/**
 * The store that a server gets: it reads nothing, keeps no state and renders `loading`.
 */
const serverStore: ZitadelSessionStore = {
  getSnapshot: () => loading,
  getServerSnapshot: () => loading,
  subscribe: () => () => {},
  refresh: () => Promise.resolve(loading),
  settled: () => Promise.resolve(loading),
};

/**
 * Returns the session store for the options as passed.
 *
 * The function reads nothing. It creates a handle the first time a key is asked for, and that handle
 * starts reading only when something subscribes, refreshes or waits. Each call resolves the project id and the proxy path from the options and
 * `configureZitadel` at that moment and keys the handle on the project id, so a framework that runs
 * it again on every render gets a stable object, and `sessionStore()` and `sessionStore({ projectId })`
 * share one handle when `projectId` is the configured one. A handle has one proxy path: a call
 * whose options resolve to the same project but another proxy path throws an error, so set the
 * proxy path once with `configureZitadel` and pass it nowhere else.
 *
 * Each read resolves the project id and the proxy path from the options and `configureZitadel` at
 * that moment, falling back to `"/__nextgen"`. A handle created before `configureZitadel` runs
 * therefore reads the configured project once it has run. A handle that holds an answer reads again
 * only on `refresh`: a change of the configuration does not restart it, and the next
 * `refresh` reads the newly configured project. With no project known, the read reports `error`
 * with the code `session.no_project` instead of reading as signed out, and options that cannot be
 * read, such as a `proxyPath` that is not a string, report `error` with the code
 * `session.read_failed`. A read never rejects. An answer with the code `session.no_project` is
 * read again by the next subscriber instead of being kept for it.
 *
 * A handle that something holds refreshes itself when the page announces a sign-out with the
 * `zitadel-signout` event. A handle that nothing holds does not, and a sign-out the page does not
 * announce is not seen, so call `refresh` after one.
 *
 * On a server it returns a store that stays `loading` and reads nothing. The real read starts in
 * the browser after hydration.
 *
 * @param options - Which project and proxy path to read; both fall back to `configureZitadel`.
 * @returns The store for those options.
 *
 * @example
 * ```ts
 * import { sessionStore } from "@zitadel/sdk-core/session";
 *
 * const store = sessionStore({ projectId: "296547382910273" });
 * const unsubscribe = store.subscribe(() => {
 *   console.log(store.getSnapshot().status);
 * });
 * await store.refresh();
 * unsubscribe();
 * ```
 */
export const sessionStore: (options?: ZitadelSessionStoreOptions) => ZitadelSessionStore =
  createKeyedResource<ZitadelSessionStore>({
    server: serverStore,
    create: createStore,
    onSignout: (handle) => {
      return handle.refresh();
    },
  });

/**
 * Whether a snapshot has an answer, which is any status but `loading`.
 *
 * @param snapshot - The snapshot to check.
 * @returns `true` once the server has answered.
 */
export function hasSessionAnswer(snapshot: Pick<ZitadelSessionSnapshot, "status">): boolean {
  return snapshot.status !== "loading";
}

/**
 * Whether a snapshot is kept for the next subscriber. A `session.no_project` answer is not kept,
 * so the next subscriber reads again once the project is configured.
 *
 * @param snapshot - The snapshot to check.
 * @returns `false` for a `session.no_project` answer, otherwise `true`.
 */
export function retainsSessionAnswer(snapshot: Pick<ZitadelSessionSnapshot, "error">): boolean {
  return snapshot.error?.code !== "session.no_project";
}

/**
 * Creates the store for one set of options.
 *
 * Everything that can throw runs inside the read's `try`, so a read never rejects: a failure
 * becomes the `error` snapshot with a code.
 *
 * @param options - The options as passed; the project is resolved on each read.
 * @returns The store.
 */
function createStore(options: ZitadelSessionStoreOptions): ZitadelSessionStore {
  return createResourceStore<ZitadelSessionSnapshot>({
    initial: loading,
    hasAnswer: hasSessionAnswer,
    retains: retainsSessionAnswer,
    read: async (previous) => {
      try {
        const resolved = resolveResourceProject(options);
        const projectId = resolved.projectId;
        const proxyPath = apiBaseUrl(resolved.proxyPath);
        if (!projectId) {
          return failed(previous, {
            code: "session.no_project",
            message:
              "No project id is known: pass `project` or `projectId`, or call configureZitadel() first.",
          });
        }
        const auth = await getSession({ projectId, proxyPath });
        return auth.isAuthenticated
          ? {
              status: "authenticated",
              session: Object.freeze(auth.session),
              error: null,
              isRefreshing: false,
            }
          : { status: "unauthenticated", session: null, error: null, isRefreshing: false };
      } catch (error) {
        return failed(previous, {
          code: "session.read_failed",
          message: error instanceof Error ? error.message : String(error),
        });
      }
    },
  });
}

/**
 * Builds the snapshot of a failed read.
 *
 * A failed read keeps the last answer and reports the failure beside it. With no answer yet, the
 * status is `error`.
 *
 * @param previous - The snapshot before the read.
 * @param error - The failure.
 * @returns The new snapshot.
 */
function failed(
  previous: ZitadelSessionSnapshot,
  error: ZitadelSessionError,
): ZitadelSessionSnapshot {
  return keepLastAnswer(
    previous,
    (snapshot) => snapshot.status === "authenticated" || snapshot.status === "unauthenticated",
    { status: "error", session: null, error: Object.freeze(error), isRefreshing: false },
  );
}
