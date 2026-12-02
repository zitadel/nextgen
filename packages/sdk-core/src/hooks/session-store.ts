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
   * Reads the session again, or joins the read that is running, and resolves with the newest answer.
   * It never rejects.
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
 * The read that is running, shared by every caller that asks while it runs.
 */
const running: {
  read?: Promise<ZitadelSessionSnapshot>;
  queued?: Promise<ZitadelSessionSnapshot>;
} = {};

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
  const previous = $session.get();
  if (previous.status === "authenticated" || previous.status === "unauthenticated") {
    return Object.freeze({ ...previous, error, isRefreshing: false });
  }
  return Object.freeze({ status: "error", session: null, error, isRefreshing: false });
}

/**
 * Runs one read of the session for the configured project, sharing it with any read that runs.
 *
 * @returns The snapshot of the read. It never rejects.
 */
function read(fresh = false): Promise<ZitadelSessionSnapshot> {
  if (running.read) {
    if (!fresh) {
      return running.read;
    }
    // The running read may have started before the change the caller reports, so one more read runs after it.
    // Chained behind the queued read too, so a refresh made while that read runs still starts a fresh one.
    const next: Promise<ZitadelSessionSnapshot> = (running.queued ?? running.read)
      .then(() => read())
      .finally(() => {
        if (running.queued === next) {
          running.queued = undefined;
        }
      });
    running.queued = next;
    return next;
  }
  const previous = $session.get();
  if (previous.status !== "loading") {
    publish(Object.freeze({ ...previous, isRefreshing: true }));
  }
  running.read = (async (): Promise<ZitadelSessionSnapshot> => {
    try {
      const config = getZitadelConfig();
      if (!config?.projectId) {
        publish(
          failed({
            code: "session.no_project",
            message: "No project id is known: call configureZitadel() before reading the session.",
          }),
        );
        return $session.get();
      }
      const auth = await getSession({
        projectId: config.projectId,
        proxyPath: apiBaseUrl(config.proxyPath ?? DEFAULT_PROXY_PATH),
      });
      publish(
        auth.isAuthenticated
          ? { status: "authenticated", session: auth.session, error: null, isRefreshing: false }
          : { status: "unauthenticated", session: null, error: null, isRefreshing: false },
      );
    } catch (error) {
      publish(
        failed({
          code: "session.read_failed",
          message: error instanceof Error ? error.message : String(error),
        }),
      );
    }
    return $session.get();
  })().finally(() => {
    running.read = undefined;
  });
  return running.read;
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
    // Forget the answer, so a later mount never shows an identity the server may have ended.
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
  refresh: () => read(true),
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
