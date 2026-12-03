import { apiBaseUrl } from "@zitadel/api/runtime/base-url";
import { atom, computed, onMount } from "nanostores";

import { DEFAULT_PROXY_PATH, getZitadelConfig, ZITADEL_CONFIGURED_EVENT } from "../config.js";
import type { ZitadelClientSession } from "../middleware.js";
import { getSession } from "../session-read.js";

/**
 * Where the session stands.
 *
 * `loading` means no answer has arrived yet. `error` means the answer is unknown, not signed out.
 */
export type ZitadelSessionStatus = "loading" | "authenticated" | "unauthenticated" | "error";

/**
 * Why a read gave no answer.
 */
export type ZitadelSessionErrorCode = "session.no_project" | "session.read_failed";

/**
 * A failed read, as plain data.
 */
export interface ZitadelSessionError {
  /**
   * A stable code to branch on.
   */
  readonly code: ZitadelSessionErrorCode;
  /**
   * A human-readable description; it can change between versions, so do not branch on it.
   */
  readonly message: string;
}

/**
 * The page's session, as the store holds it.
 */
export interface ZitadelSessionSnapshot {
  /**
   * Where the read stands.
   */
  readonly status: ZitadelSessionStatus;
  /**
   * The client-safe identity of the signed-in user, or `null` unless `authenticated`.
   */
  readonly session: Readonly<ZitadelClientSession> | null;
  /**
   * Why the latest read failed, or `null` when it succeeded.
   */
  readonly error: ZitadelSessionError | null;
  /**
   * Whether a read is running over an earlier answer.
   */
  readonly isRefreshing: boolean;
}

/**
 * The page's session store.
 *
 * It reads the project and proxy path that `configureZitadel()` set up. The store holds one answer
 * for the page; it reads when something subscribes, and forgets the answer one second after the
 * last subscriber leaves.
 */
export interface ZitadelSessionStore {
  /**
   * Returns the current snapshot. The same object is returned until the snapshot changes.
   */
  getSnapshot: () => ZitadelSessionSnapshot;
  /**
   * Returns the snapshot to render on a server and to hydrate from: always `loading`.
   */
  getServerSnapshot: () => ZitadelSessionSnapshot;
  /**
   * Listens for changes and returns the function that stops listening. It is not called on connect.
   *
   * @param listener - Called with the snapshot after each change.
   */
  subscribe: (listener: (snapshot: ZitadelSessionSnapshot) => void) => () => void;
  /**
   * Reads the session again and resolves with the answer of the newest read. An answer from a read
   * that began earlier is never shown. It never rejects.
   */
  refresh: () => Promise<ZitadelSessionSnapshot>;
  /**
   * Resolves with the newest answer once no read is running, reading one if needed. It never rejects.
   */
  settled: () => Promise<ZitadelSessionSnapshot>;
}

const loading: ZitadelSessionSnapshot = Object.freeze({
  status: "loading",
  session: null,
  error: null,
  isRefreshing: false,
});

/**
 * The page's session. Its lifecycle is nanostores' `onMount`: the first subscriber starts it, and
 * it is dropped one second after the last subscriber leaves.
 */
const $session = atom<ZitadelSessionSnapshot>(loading);

/**
 * The newest read.
 *
 * `generation` moves on with every read and when the store is forgotten; a read publishes its
 * answer only while its generation is still the current one, so the newest read always wins and a
 * read begun before the store was forgotten never publishes. `current` is the newest read while it
 * runs.
 */
const reads: {
  generation: number;
  current?: Promise<void>;
} = { generation: 0 };

/**
 * Publishes a snapshot to every subscriber.
 *
 * A read that finds the same user as the last one keeps the last `session` object, so a framework
 * that compares by reference sees no change and re-renders nothing that depends only on it.
 *
 * @param snapshot - The new snapshot.
 */
function publish(snapshot: ZitadelSessionSnapshot): void {
  const previous = $session.get().session;
  const next = snapshot.session;
  const unchanged =
    previous !== null &&
    next !== null &&
    previous.userId === next.userId &&
    previous.identifier === next.identifier &&
    previous.identifierProperty === next.identifierProperty &&
    previous.display === next.display;
  try {
    // Freeze the identity and the error too, so no subscriber can change what every other one reads.
    $session.set(
      Object.freeze({
        ...snapshot,
        session: unchanged ? previous : next ? Object.freeze({ ...next }) : null,
        error: snapshot.error ? Object.freeze({ ...snapshot.error }) : null,
      }),
    );
  } catch (error) {
    // A subscriber threw. That is the subscriber's failure, not the read's: the answer stands, and the
    // read, `refresh()` and `settled()` go on as if it had not.
    console.error("[zitadel] a session store subscriber threw:", error);
  }
}

/**
 * Builds the snapshot of a failed read. A failed read keeps the last answer and reports the failure.
 *
 * @param error - The failure.
 * @returns The snapshot to publish.
 */
function failed(error: ZitadelSessionError): ZitadelSessionSnapshot {
  const previous = $session.value ?? loading;
  if (previous.status === "authenticated" || previous.status === "unauthenticated") {
    return Object.freeze({ ...previous, error, isRefreshing: false });
  }
  return Object.freeze({ status: "error", session: null, error, isRefreshing: false });
}

/**
 * Starts a read of the session for the configured project. It replaces any read still running,
 * whose answer is then dropped.
 *
 * The read never touches the atom through `get()`, which would mount the store from inside a read.
 */
function read(): void {
  reads.generation += 1;
  const generation = reads.generation;
  const publishIfCurrent = (snapshot: ZitadelSessionSnapshot): void => {
    if (generation === reads.generation) {
      publish(snapshot);
    }
  };
  const previous = $session.value ?? loading;
  if (previous.status !== "loading" && !previous.isRefreshing) {
    publish(Object.freeze({ ...previous, isRefreshing: true }));
  }
  const current: Promise<void> = (async (): Promise<void> => {
    try {
      const config = getZitadelConfig();
      if (!config?.projectId) {
        publishIfCurrent(
          failed({
            code: "session.no_project",
            message: "No project id is known: call configureZitadel() before reading the session.",
          }),
        );
        return;
      }
      const auth = await getSession({
        projectId: config.projectId,
        proxyPath: apiBaseUrl(config.proxyPath ?? DEFAULT_PROXY_PATH),
      });
      publishIfCurrent(
        auth.isAuthenticated
          ? { status: "authenticated", session: auth.session, error: null, isRefreshing: false }
          : { status: "unauthenticated", session: null, error: null, isRefreshing: false },
      );
    } catch (error) {
      publishIfCurrent(
        failed({
          code: "session.read_failed",
          message: error instanceof Error ? error.message : String(error),
        }),
      );
    }
  })().finally(() => {
    if (reads.current === current) {
      reads.current = undefined;
    }
  });
  reads.current = current;
}

/**
 * Resolves once no read runs any more, so with the answer of the newest read, however many reads
 * replace one another meanwhile. It holds the store, so the answer is not forgotten while the caller
 * waits for a slow read.
 *
 * @returns The current snapshot once the newest read has answered. It never rejects.
 */
async function newestAnswer(): Promise<ZitadelSessionSnapshot> {
  const stop = $session.listen(() => {});
  try {
    while (reads.current) {
      await reads.current;
    }
    return $session.get();
  } finally {
    stop();
  }
}

/**
 * Reads again once a project is known, when the store holds the answer that none was. A store that
 * mounted after `configureZitadel()` already read with the project, so the event, which fires a
 * moment after the call, would only repeat that read.
 */
function readOnceConfigured(): void {
  if (($session.value ?? loading).error?.code === "session.no_project") {
    read();
  }
}

/**
 * The events after which the store reads again, and what each one runs. A sign-out fires once the
 * server has ended the session, and the configuration event once a project is known.
 * `zitadel-flow-complete` is not one of them: it fires before the sign-in is exchanged for the
 * session cookie, so a read then would answer signed out.
 */
const events: ReadonlyArray<readonly [string, () => void]> = [
  ["zitadel-signout", read],
  [ZITADEL_CONFIGURED_EVENT, readOnceConfigured],
];

onMount($session, () => {
  read();
  for (const [event, handler] of events) {
    document.addEventListener(event, handler);
  }
  return () => {
    for (const [event, handler] of events) {
      document.removeEventListener(event, handler);
    }
    // Forget the answer, so a later mount never shows an identity the server may have ended. The
    // reads begun before now are abandoned: their answers are dropped, and the next mount reads again.
    reads.generation += 1;
    reads.current = undefined;
    $session.set(loading);
  };
});

/**
 * The page's session store. Components share it: every call returns the same store.
 *
 * On a server it returns a store that reads nothing and stays `loading`.
 *
 * @returns The session store.
 *
 * @example
 * ```ts
 * import { sessionStore } from "@zitadel/sdk-core/session";
 *
 * const store = sessionStore();
 * const unsubscribe = store.subscribe(() => {
 *   console.log(store.getSnapshot().status);
 * });
 * await store.refresh();
 * unsubscribe();
 * ```
 */
export function sessionStore(): ZitadelSessionStore {
  if (typeof window === "undefined") {
    return serverStore;
  }
  return browserStore;
}

const serverStore: ZitadelSessionStore = {
  getSnapshot: () => loading,
  getServerSnapshot: () => loading,
  subscribe: () => () => {},
  refresh: () => Promise.resolve(loading),
  settled: () => Promise.resolve(loading),
};

const browserStore: ZitadelSessionStore = {
  // The value, not `get()`: `get()` mounts an idle store and so starts a read. Only a subscriber reads.
  getSnapshot: () => $session.value ?? loading,
  getServerSnapshot: () => loading,
  subscribe: (listener) => $session.listen(listener),
  refresh: () => {
    const before = reads.generation;
    // Holding the store mounts it when nothing did, and that mount starts a read of its own.
    const release = $session.listen(() => {});
    if (reads.generation === before) {
      read();
    }
    return newestAnswer().finally(release);
  },
  settled: newestAnswer,
};

/**
 * The session as a user view: the session's answer, with the user in place of the session.
 */
export type ZitadelUserSnapshot = Omit<ZitadelSessionSnapshot, "session"> & {
  /**
   * The signed-in user, or `null` unless `authenticated`.
   */
  readonly user: Readonly<ZitadelClientSession> | null;
};

/**
 * The user views made so far, one per session snapshot, so the same session snapshot always gives the
 * same user snapshot.
 */
const userViews = new WeakMap<ZitadelSessionSnapshot, ZitadelUserSnapshot>();

/**
 * The user view of a session snapshot: the same answer, with the user in place of the session.
 *
 * @param snapshot - The session snapshot.
 * @returns The user snapshot, the same object for the same session snapshot.
 */
export function userView(snapshot: ZitadelSessionSnapshot): ZitadelUserSnapshot {
  const known = userViews.get(snapshot);
  if (known) {
    return known;
  }
  const { session, ...rest } = snapshot;
  const view: ZitadelUserSnapshot = Object.freeze({ ...rest, user: session });
  userViews.set(snapshot, view);
  return view;
}

/**
 * The current session snapshot, read without mounting the store.
 *
 * @returns The snapshot the store holds now.
 */
export function currentSession(): ZitadelSessionSnapshot {
  return $session.value ?? loading;
}

/**
 * The user view of the session, derived from the session atom.
 */
export const $user = computed($session, userView);
