import { apiBaseUrl } from "@zitadel/api/runtime/base-url";
import { atom, computed } from "nanostores";

import { DEFAULT_PROXY_PATH, getZitadelConfig } from "../config.js";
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
 * for the page: it reads when something first subscribes and keeps the answer for the rest of the
 * page's life. It reads again on `refresh()`, on sign-out, and when a later subscriber finds no
 * answer.
 */
export interface ZitadelSessionStore {
  /**
   * Returns the current snapshot. The same object is returned until the snapshot changes.
   */
  readonly getSnapshot: () => ZitadelSessionSnapshot;
  /**
   * Returns the snapshot to render on a server and to hydrate from: always `loading`.
   */
  readonly getServerSnapshot: () => ZitadelSessionSnapshot;
  /**
   * Listens for changes and returns the function that stops listening. It is not called on connect.
   *
   * @param listener - Called with the snapshot after each change.
   */
  readonly subscribe: (listener: (snapshot: ZitadelSessionSnapshot) => void) => () => void;
  /**
   * Reads the session again and resolves with the newest answer; a read that began earlier is dropped.
   * It never rejects.
   */
  readonly refresh: () => Promise<ZitadelSessionSnapshot>;
  /**
   * Resolves with the newest answer once no read runs, reading one if needed. It never rejects.
   */
  readonly settled: () => Promise<ZitadelSessionSnapshot>;
}

const loading: ZitadelSessionSnapshot = Object.freeze({
  status: "loading",
  session: null,
  error: null,
  isRefreshing: false,
});

/**
 * The page's session. It is kept for the life of the page; nothing drops it when subscribers leave.
 */
const $session = atom<ZitadelSessionSnapshot>(loading);

/**
 * The reads of the session. Each read takes the next generation, and only the newest one publishes,
 * so an answer from a read that began earlier never replaces a newer one.
 */
const reads: { generation: number; current?: Promise<void>; replaced: Replaced } = {
  generation: 0,
  replaced: replacedSignal(),
};

/**
 * A promise that settles when a newer read replaces the running one, so a caller waiting on the
 * running read moves on to the newer read, even when the running one never answers.
 */
type Replaced = {
  promise: Promise<void>;
  wake: () => void;
};

/**
 * Creates the signal for the reads that start before the next one replaces them.
 *
 * @returns A pending promise and the function that settles it.
 */
function replacedSignal(): Replaced {
  const signal: Replaced = {
    promise: Promise.resolve(),
    wake: () => {},
  };
  signal.promise = new Promise<void>((resolve) => {
    signal.wake = resolve;
  });
  return signal;
}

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
  $session.set(
    Object.freeze({
      ...snapshot,
      session: unchanged ? previous : next,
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
  const previous = $session.get();
  if (previous.status === "authenticated" || previous.status === "unauthenticated") {
    return Object.freeze({ ...previous, error, isRefreshing: false });
  }
  return Object.freeze({ status: "error", session: null, error, isRefreshing: false });
}

/**
 * Asks the server for the session of the configured project.
 *
 * @returns The snapshot of the answer. It never rejects.
 */
async function answer(): Promise<ZitadelSessionSnapshot> {
  try {
    const config = getZitadelConfig();
    if (!config?.projectId) {
      return failed({
        code: "session.no_project",
        message: "No project id is known: call configureZitadel() before reading the session.",
      });
    }
    const auth = await getSession({
      projectId: config.projectId,
      proxyPath: apiBaseUrl(config.proxyPath ?? DEFAULT_PROXY_PATH),
    });
    return auth.isAuthenticated
      ? { status: "authenticated", session: auth.session, error: null, isRefreshing: false }
      : { status: "unauthenticated", session: null, error: null, isRefreshing: false };
  } catch (error) {
    return failed({
      code: "session.read_failed",
      message: error instanceof Error ? error.message : String(error),
    });
  }
}

/**
 * Waits until no read runs, so the answer is the newest read's.
 *
 * @returns The snapshot once no read runs. It never rejects.
 */
async function newestAnswer(): Promise<ZitadelSessionSnapshot> {
  while (reads.current) {
    await Promise.race([reads.current, reads.replaced.promise]);
  }
  return $session.get();
}

/**
 * Starts a read of the session for the configured project. It replaces any read still running,
 * whose answer is then dropped.
 *
 * @returns The snapshot of the newest read. It never rejects.
 */
function read(): Promise<ZitadelSessionSnapshot> {
  reads.generation += 1;
  const generation = reads.generation;
  reads.replaced.wake();
  reads.replaced = replacedSignal();
  const previous = $session.get();
  if (previous.status !== "loading" && !previous.isRefreshing) {
    publish(Object.freeze({ ...previous, isRefreshing: true }));
  }
  const run = answer().then((snapshot) => {
    if (generation === reads.generation) {
      publish(snapshot);
    }
  });
  // A subscriber may have started a newer read while the refreshing snapshot was published above;
  // that read is the one to wait for, so an older read never takes its place.
  if (generation === reads.generation) {
    reads.current = run;
  }
  void run.finally(() => {
    if (reads.current === run) {
      reads.current = undefined;
    }
  });
  return newestAnswer();
}

/**
 * Whether the store listens for the page events that change the session.
 */
const events: { listening: boolean } = { listening: false };

/**
 * Starts listening, once per page, for the events that change the session. The listeners stay for
 * the life of the page, so a sign-out is seen even while nothing subscribes.
 */
function listenForChanges(): void {
  if (events.listening) {
    return;
  }
  events.listening = true;
  const onEvent = (): void => {
    void read();
  };
  document.addEventListener("zitadel-signout", onEvent);
  document.addEventListener("zitadel-flow-complete", onEvent);
}

/**
 * Resolves with an answer, reading only when the store has none and no read runs. A failed read
 * is not an answer, so a later caller reads again.
 *
 * @returns The newest snapshot. It never rejects.
 */
function ensureAnswer(): Promise<ZitadelSessionSnapshot> {
  listenForChanges();
  const current = $session.get();
  const answered = current.status === "authenticated" || current.status === "unauthenticated";
  if (answered && !reads.current) {
    return Promise.resolve(current);
  }
  if (reads.current) {
    return newestAnswer();
  }
  return read();
}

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
  subscribe: (listener) => {
    const stop = $session.listen(listener);
    void ensureAnswer();
    return stop;
  },
  refresh: () => {
    listenForChanges();
    return read();
  },
  settled: () => {
    return ensureAnswer();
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
