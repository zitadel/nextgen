import { getZitadelConfig, ZITADEL_CONFIGURED_EVENT } from "@zitadel/api/config";
import { DEFAULT_PROXY_PATH, apiBaseUrl } from "@zitadel/api/runtime/base-url";
import { nanoquery } from "@nanostores/query";
import { atom, computed, onMount } from "nanostores";

import type { ZitadelClientAuthResult, ZitadelClientSession } from "../middleware.js";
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
   * Resolves with the first answer, reading it if needed. It never rejects.
   */
  settled: () => Promise<ZitadelSessionSnapshot>;
}

/**
 * The session as a user view: the session's answer, with the user in place of the session.
 */
export type ZitadelUserSnapshot = Omit<ZitadelSessionSnapshot, "session"> & {
  /**
   * The signed-in user, or `null` unless `authenticated`.
   */
  readonly user: Readonly<ZitadelClientSession> | null;
};

const loading: ZitadelSessionSnapshot = Object.freeze({
  status: "loading",
  session: null,
  error: null,
  isRefreshing: false,
});

/**
 * The failure of a read that ran before `configureZitadel()`.
 */
class MissingProjectError extends Error {
  /**
   * Creates the failure with the message the snapshot shows.
   */
  constructor() {
    super("No project id is known: call configureZitadel() before reading the session.");
  }
}

/**
 * Which read the store shows. Every reason to read again moves it on, which gives the read a new
 * key; the query library publishes only the answer of the current key, so an answer from a read
 * that began earlier is dropped instead of shown.
 */
const $generation = atom(0);

const [createFetcherStore] = nanoquery({
  dedupeTime: 0,
  cacheLifetime: 0,
  onErrorRetry: null,
  revalidateOnFocus: true,
});

/**
 * The read of `GET /sessions/me` for the configured project.
 */
const $read = createFetcherStore<ZitadelClientAuthResult>(["session:", $generation], {
  fetcher: async () => {
    const config = getZitadelConfig();
    if (!config?.projectId) {
      throw new MissingProjectError();
    }
    return getSession({
      projectId: config.projectId,
      proxyPath: apiBaseUrl(config.proxyPath ?? DEFAULT_PROXY_PATH),
    });
  },
});

/**
 * Freezes a snapshot and the identity and error in it, so no subscriber can change what every other
 * one reads.
 *
 * @param snapshot - The snapshot to freeze.
 * @returns The frozen snapshot.
 */
function frozen(snapshot: ZitadelSessionSnapshot): ZitadelSessionSnapshot {
  return Object.freeze({
    ...snapshot,
    session: snapshot.session ? Object.freeze({ ...snapshot.session }) : null,
    error: snapshot.error ? Object.freeze({ ...snapshot.error }) : null,
  });
}

/**
 * Describes a failed read as plain data.
 *
 * @param error - What the read threw.
 * @returns The error of the snapshot.
 */
function describe(error: unknown): ZitadelSessionError {
  if (error instanceof MissingProjectError) {
    return { code: "session.no_project", message: error.message };
  }
  return {
    code: "session.read_failed",
    message: error instanceof Error ? error.message : String(error),
  };
}

/**
 * Whether the read still runs under an earlier generation's key. The query library moves to the
 * new key a moment after the generation changes, and the store counts as reading from the start.
 *
 * @param generation - The current generation.
 * @returns `true` while the read has not reached the generation.
 */
function isBehind(generation: number): boolean {
  return $read.key !== undefined && $read.key !== `session:${generation}`;
}

/**
 * The last snapshot shown, so a read running over an answer keeps it, and a failed read keeps the
 * answer it could not renew. It goes back to `loading` when the store is forgotten.
 */
const shown: { snapshot: ZitadelSessionSnapshot } = { snapshot: loading };

/**
 * The page's session. It follows the read; nanostores keeps it, and so the read, for one second
 * after the last subscriber leaves.
 */
const $session = computed([$read, $generation], (value, generation): ZitadelSessionSnapshot => {
  const previous = shown.snapshot;
  const answered = previous.status === "authenticated" || previous.status === "unauthenticated";
  if (value.loading || isBehind(generation)) {
    if (previous.status === "loading" || previous.isRefreshing) {
      return previous;
    }
    shown.snapshot = frozen({ ...previous, isRefreshing: true });
  } else if (value.error !== undefined) {
    const error = describe(value.error);
    shown.snapshot = frozen(
      answered
        ? { ...previous, error, isRefreshing: false }
        : { status: "error", session: null, error, isRefreshing: false },
    );
  } else if (value.data !== undefined) {
    shown.snapshot = frozen(
      value.data.isAuthenticated
        ? { status: "authenticated", session: value.data.session, error: null, isRefreshing: false }
        : { status: "unauthenticated", session: null, error: null, isRefreshing: false },
    );
  } else {
    shown.snapshot = loading;
  }
  return shown.snapshot;
});

/**
 * Starts a read that replaces any read still running.
 */
function readAgain(): void {
  $generation.set($generation.get() + 1);
}

onMount($session, () => {
  const events = ["zitadel-signout", "zitadel-flow-complete", ZITADEL_CONFIGURED_EVENT];
  for (const event of events) {
    document.addEventListener(event, readAgain);
  }
  return () => {
    for (const event of events) {
      document.removeEventListener(event, readAgain);
    }
    // Forget the answer, so a later mount never shows an identity the server may have ended, and
    // move on the generation, so the next mount reads again instead of joining a read begun now.
    shown.snapshot = loading;
    $generation.set($generation.get() + 1);
  };
});

/**
 * Resolves with the answer of the read of the current generation, holding the store until then so
 * the answer is not forgotten while the caller waits.
 *
 * @returns The snapshot of that answer. It never rejects.
 */
function answer(): Promise<ZitadelSessionSnapshot> {
  return new Promise((resolve) => {
    const wait = { done: false, stop: (): void => {} };
    const check = (snapshot: ZitadelSessionSnapshot): void => {
      const current = $read.key === `session:${$generation.get()}`;
      if (wait.done || !current || snapshot.isRefreshing || snapshot.status === "loading") {
        return;
      }
      wait.done = true;
      resolve(snapshot);
      queueMicrotask(() => {
        wait.stop();
      });
    };
    wait.stop = $session.subscribe(check);
  });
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
  subscribe: (listener) => $session.listen(listener),
  refresh: () => {
    readAgain();
    return answer();
  },
  settled: answer,
};

/**
 * The user view of the session, derived from the session.
 */
export const $user = computed($session, (snapshot): ZitadelUserSnapshot => {
  const { session, ...rest } = snapshot;
  return Object.freeze({ ...rest, user: session });
});
