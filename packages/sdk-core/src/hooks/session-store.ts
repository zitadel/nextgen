import { DEFAULT_PROXY_PATH, getZitadelConfig } from "@zitadel/api/config";
import { apiBaseUrl } from "@zitadel/api/runtime/base-url";
import { atom, computed, onMount } from "nanostores";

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
   * Reads the session again, after any read that is already running, and resolves with that answer.
   * Calls made before the next read starts share it. It never rejects.
   */
  refresh: () => Promise<ZitadelSessionSnapshot>;
  /**
   * Resolves with the first answer, reading it if needed. It never rejects.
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
 * The reads in flight, and the generation they belong to.
 *
 * `read` is the read that is running, shared by every caller that asks while it runs. `queued` is
 * the one read that waits for it, shared by every `refresh()` made before that read starts. `started`
 * counts the reads begun so far. `epoch` changes when the store is forgotten, so a read begun before
 * that never publishes its answer into the next generation.
 */
const running: {
  read?: Promise<ZitadelSessionSnapshot>;
  queued?: Promise<ZitadelSessionSnapshot>;
  started: number;
  epoch: number;
} = { started: 0, epoch: 0 };

/**
 * Publishes a snapshot to every subscriber.
 *
 * @param snapshot - The new snapshot.
 */
function publish(snapshot: ZitadelSessionSnapshot): void {
  // Freeze the identity and the error too, so no subscriber can change what every other one reads.
  $session.set(
    Object.freeze({
      ...snapshot,
      session: snapshot.session ? Object.freeze({ ...snapshot.session }) : null,
      error: snapshot.error ? Object.freeze({ ...snapshot.error }) : null,
    }),
  );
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
 * Runs one read of the session for the configured project, sharing it with any read that runs.
 *
 * The read never touches the atom through `get()`, which would mount the store from inside a read.
 * Its answer is dropped when the store was forgotten while it ran.
 *
 * @returns The snapshot of the read. It never rejects.
 */
function read(): Promise<ZitadelSessionSnapshot> {
  if (running.read) {
    return running.read;
  }
  const epoch = running.epoch;
  const publishIfCurrent = (snapshot: ZitadelSessionSnapshot): void => {
    if (epoch === running.epoch) {
      publish(snapshot);
    }
  };
  const previous = $session.value ?? loading;
  if (previous.status !== "loading") {
    publish(Object.freeze({ ...previous, isRefreshing: true }));
  }
  running.started += 1;
  const current: Promise<ZitadelSessionSnapshot> = (async (): Promise<ZitadelSessionSnapshot> => {
    try {
      const config = getZitadelConfig();
      if (!config?.projectId) {
        publishIfCurrent(
          failed({
            code: "session.no_project",
            message: "No project id is known: call configureZitadel() before reading the session.",
          }),
        );
        return $session.value ?? loading;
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
    return $session.value ?? loading;
  })().finally(() => {
    if (running.read === current) {
      running.read = undefined;
    }
  });
  running.read = current;
  return current;
}

/**
 * Reads the session for a caller that reports a change: the answer reflects the server as it is after
 * this call, never a read that began before it.
 *
 * With no read running it reads now. A read that this call itself started, by mounting the store,
 * counts. Otherwise one read waits for the running read, and every call made before that read starts
 * shares it; a call made once it runs waits for the next one.
 *
 * @returns The snapshot of the read. It never rejects.
 */
function readAfterNow(): Promise<ZitadelSessionSnapshot> {
  const startedBefore = running.started;
  // Mounting the store starts its first read, which began after this call and so counts.
  $session.get();
  if (!running.read) {
    return read();
  }
  if (running.started > startedBefore) {
    return running.read;
  }
  if (running.queued) {
    return running.queued;
  }
  const epoch = running.epoch;
  const queued: Promise<ZitadelSessionSnapshot> = running.read.then(() => {
    if (epoch !== running.epoch) {
      return $session.value ?? loading;
    }
    if (running.queued === queued) {
      running.queued = undefined;
    }
    return read();
  });
  running.queued = queued;
  return queued;
}

onMount($session, () => {
  void read();
  const onEvent = (): void => {
    void read();
  };
  document.addEventListener("zitadel-signout", onEvent);
  document.addEventListener("zitadel-flow-complete", onEvent);
  return () => {
    document.removeEventListener("zitadel-signout", onEvent);
    document.removeEventListener("zitadel-flow-complete", onEvent);
    // Forget the answer, so a later mount never shows an identity the server may have ended. The reads
    // begun before now are abandoned: their answers are dropped, and the next mount reads again.
    running.epoch += 1;
    running.read = undefined;
    running.queued = undefined;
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
  getSnapshot: () => $session.get(),
  getServerSnapshot: () => loading,
  subscribe: (listener) => $session.listen(listener),
  refresh: readAfterNow,
  settled: () => {
    const current = $session.get();
    if (current.status !== "loading" && !running.read) {
      return Promise.resolve(current);
    }
    return read();
  },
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
 * The user view of the session, derived from the session atom.
 */
export const $user = computed($session, (snapshot): ZitadelUserSnapshot => {
  const { session, ...rest } = snapshot;
  return Object.freeze({ ...rest, user: session });
});
