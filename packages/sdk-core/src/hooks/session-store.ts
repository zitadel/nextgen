import { getZitadelConfig, type ZitadelProject } from "../config.js";
import { apiBaseUrl } from "@zitadel/api/runtime/base-url";

import type { ZitadelClientSession } from "../middleware.js";
import { getSession } from "../session-read.js";
import { createResourceStore } from "./resource-store.js";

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
 * through a misrouted proxy or an unreachable backend.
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
 * The properties mirror the project props of the widgets. All of them are optional, because each
 * falls back to what `configureZitadel` configured on the page.
 *
 * @example
 * ```ts
 * const options: ZitadelSessionStoreOptions = { projectId: "296547382910273" };
 * ```
 */
export interface ZitadelSessionStoreOptions {
  /**
   * The project handle that `configureZitadel` returned.
   *
   * It wins over {@link ZitadelSessionStoreOptions.projectId} and {@link ZitadelSessionStoreOptions.proxyPath}.
   */
  project?: ZitadelProject;
  /**
   * The project id to read the session for.
   *
   * It is read when no project handle is passed. A session of another project reads as signed out.
   */
  projectId?: string;
  /**
   * The same-origin proxy path that the read calls.
   *
   * It is read when no project handle is passed.
   *
   * @defaultValue The path from `configureZitadel` when it has run, else "/__nextgen".
   */
  proxyPath?: string;
}

/**
 * One session read, shared by everything on the page that passes the same options.
 *
 * It follows the contract of an external store, so a framework SDK binds its reactivity to
 * {@link ZitadelSessionStore.subscribe} and {@link ZitadelSessionStore.getSnapshot}, and uses
 * {@link ZitadelSessionStore.getServerSnapshot} for what a server renders and what hydration starts from.
 * Handles are keyed on the options as passed, and the project is read per request. Sharing the
 * handle means that a header, a menu and a guard that pass the same options cause one request and
 * not three.
 */
export interface ZitadelSessionStore {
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
   * The first subscriber starts the read. Each call adds one subscription, even for a function
   * that already listens, and its returned function removes only that one. When the last one
   * leaves, the answer stays for 1000 ms and is then forgotten, so a later subscriber reads again,
   * while a subscriber that comes back within that time, as in the simulated remount of React
   * StrictMode or a route change, keeps the read instead of starting another.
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
   * that uses the same handle without a page load. Without subscribers, the answer stays for
   * 1000 ms after it arrives and is then forgotten.
   */
  refresh: () => Promise<ZitadelSessionSnapshot>;
  /**
   * Resolves with the first snapshot that is not `loading`.
   *
   * Use it in a route guard or a loader that waits for an answer without subscribing. It never
   * rejects. On a server it resolves at once with the `loading` snapshot, so do not guard routes
   * with it during server rendering.
   */
  settled: () => Promise<ZitadelSessionSnapshot>;
}

/**
 * The proxy path used when neither the options nor `configureZitadel` name one.
 */
const DEFAULT_PROXY_PATH = "/__nextgen";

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
 * One handle per key, so a framework that runs {@link sessionStore} again gets the same one.
 */
const stores = new Map<string, ZitadelSessionStore>();

/**
 * Returns the session store for the options as passed.
 *
 * The function is pure: it reads nothing and creates no shared state until something subscribes,
 * refreshes or waits. Handles are keyed on the options as passed, so a framework that runs it
 * again on every render with the same options gets a stable object, while `sessionStore()` and
 * `sessionStore({ projectId })` are two handles.
 *
 * The project is read per request: each read resolves the project id and the proxy path from the
 * options and `configureZitadel` at that moment, falling back to `"/__nextgen"`. A handle created
 * before `configureZitadel` runs therefore reads the configured project once it has run. With no
 * project known, the read reports `error` with the code `session.no_project` instead of reading as
 * signed out.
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
export function sessionStore(options: ZitadelSessionStoreOptions = {}): ZitadelSessionStore {
  if (typeof window === "undefined") {
    return serverStore;
  }
  const key = JSON.stringify([
    options.project?.projectId ?? null,
    options.project?.proxyPath ?? null,
    options.projectId ?? null,
    options.proxyPath ?? null,
  ]);
  let store = stores.get(key);
  if (!store) {
    store = createStore({
      project: options.project,
      projectId: options.projectId,
      proxyPath: options.proxyPath,
    });
    stores.set(key, store);
  }
  return store;
}

/**
 * Creates the store for one set of options.
 *
 * @param options - The options as passed; the project is resolved on each read.
 * @returns The store.
 */
function createStore(options: ZitadelSessionStoreOptions): ZitadelSessionStore {
  return createResourceStore<ZitadelSessionSnapshot>({
    initial: loading,
    hasAnswer: (snapshot) => snapshot.status !== "loading",
    read: async (previous) => {
      const configured = getZitadelConfig();
      const projectId =
        options.project?.projectId || options.projectId || configured?.projectId || "";
      const proxyPath = apiBaseUrl(
        options.project?.proxyPath ??
          options.proxyPath ??
          configured?.proxyPath ??
          DEFAULT_PROXY_PATH,
      );
      if (!projectId) {
        return failed(previous, {
          code: "session.no_project",
          message:
            "No project id is known: pass `project` or `projectId`, or call configureZitadel() first.",
        });
      }
      try {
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
  const frozen = Object.freeze(error);
  if (previous.status === "authenticated" || previous.status === "unauthenticated") {
    return { ...previous, error: frozen, isRefreshing: false };
  }
  return { status: "error", session: null, error: frozen, isRefreshing: false };
}

/**
 * Forgets every shared handle, so that each test starts from a fresh page.
 *
 * It is for tests only. Calling it in an app drops the reads that mounted components still use.
 *
 * @internal
 */
export function _resetSessionStoresForTesting(): void {
  stores.clear();
}
