import { apiBaseUrl } from "@zitadel/api/runtime/base-url";
import { atom, computed } from "nanostores";

import { DEFAULT_PROXY_PATH, getZitadelConfig, ZITADEL_CONFIGURED_EVENT } from "../config.js";
import type { ZitadelClientSession } from "../middleware.js";
import { getSession } from "../session-read.js";

/**
 * Where the session stands.
 *
 * `loading` means no answer has arrived yet. `error` means the answer is unknown, not signed out.
 *
 * The server may add values, so handle an unknown one with a default branch.
 */
export type ZitadelSessionStatus = "loading" | "authenticated" | "unauthenticated" | "error";

/**
 * Why a read gave no answer.
 *
 * `session.no_project` means no project id is known, because `configureZitadel()` has not run; it is
 * a misconfiguration. `session.read_failed` means the server answered something other than a session
 * or a signed-out answer, for example through a misrouted proxy.
 *
 * The server may add codes, so handle an unknown one with a default branch.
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
 * page's life. It reads again only on `refresh()`, on sign-out, and once `configureZitadel()`
 * supplies the project it lacked. A failed read is an answer too: a later subscriber does not read
 * again, so mounting a component never starts a read after the first one.
 */
export interface ZitadelSessionStore {
  /**
   * Returns the current snapshot. The same object is returned until the snapshot changes.
   *
   * @returns The current snapshot.
   */
  readonly getSnapshot: () => ZitadelSessionSnapshot;
  /**
   * Returns the snapshot to render on a server and to hydrate from: always `loading`.
   *
   * @returns The `loading` snapshot.
   */
  readonly getServerSnapshot: () => ZitadelSessionSnapshot;
  /**
   * Calls the listener at once with the current snapshot, then after each change, as a Svelte store
   * does, and returns the function that stops listening.
   *
   * @param listener - Called with the snapshot after each change.
   * @returns The function that stops listening.
   */
  readonly subscribe: (listener: (snapshot: ZitadelSessionSnapshot) => void) => () => void;
  /**
   * Reads the session again and resolves with the answer of the newest read. An answer from a read
   * that began earlier is never shown. It never rejects.
   *
   * @returns The session snapshot of the newest read.
   */
  readonly refresh: () => Promise<ZitadelSessionSnapshot>;
  /**
   * Resolves with the newest answer once no read is running, reading one if needed. It never rejects.
   *
   * @returns The newest session snapshot.
   */
  readonly settled: () => Promise<ZitadelSessionSnapshot>;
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
 * The page's session. It is kept for the life of the page; nothing drops it when subscribers leave.
 */
const $session = atom<ZitadelSessionSnapshot>(loading);

/**
 * The newest read.
 *
 * `generation` moves on with every read; a read publishes its answer only while its generation is
 * still the current one, so the newest read always wins. `current` is the newest read while it runs.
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
  const previous = ($session.value ?? loading).session;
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
 * Hands a new subscriber the current snapshot, as a Svelte store does on subscribe. A subscriber that
 * throws is the subscriber's failure, not the store's, so it is logged and the subscription stands,
 * as it does for a later change.
 *
 * @param listener - The new subscriber.
 * @param snapshot - The current snapshot.
 *
 * @internal
 */
export function handOver<S>(listener: (snapshot: S) => void, snapshot: S): void {
  try {
    listener(snapshot);
  } catch (error) {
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
 */
function read(): void {
  reads.generation += 1;
  const generation = reads.generation;
  reads.replaced.wake();
  reads.replaced = replacedSignal();
  const publishIfCurrent = (snapshot: ZitadelSessionSnapshot): void => {
    if (generation === reads.generation) {
      publish(snapshot);
    }
  };
  const previous = $session.value ?? loading;
  // The read starts a microtask later, so it is registered as the newest read before any subscriber
  // hears of it, and a `settled()` called from that notification waits for its answer.
  const current: Promise<void> = Promise.resolve()
    .then(async (): Promise<void> => {
      try {
        const config = getZitadelConfig();
        if (!config?.projectId) {
          publishIfCurrent(
            failed({
              code: "session.no_project",
              message:
                "No project id is known: call configureZitadel() before reading the session.",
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
    })
    .finally(() => {
      if (reads.current === current) {
        reads.current = undefined;
      }
    });
  reads.current = current;
  if (previous.status !== "loading" && !previous.isRefreshing) {
    publish(Object.freeze({ ...previous, isRefreshing: true }));
  }
}

/**
 * Resolves once no read runs any more, so with the answer of the newest read, however many reads
 * replace one another meanwhile.
 *
 * @returns The current snapshot once the newest read has answered. It never rejects.
 */
async function newestAnswer(): Promise<ZitadelSessionSnapshot> {
  while (reads.current) {
    await Promise.race([reads.current, reads.replaced.promise]);
  }
  return $session.value ?? loading;
}

/**
 * Reads again once a project is known, when the store holds the answer that none was. A store that
 * started after `configureZitadel()` already read with the project, so the event, which fires a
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

/**
 * Whether the store has started listening for the events above.
 */
const lifecycle: { started: boolean } = { started: false };

/**
 * Starts listening, once per page, for the events that change the session. The listeners stay for
 * the life of the page, so a sign-out is seen even while nothing subscribes.
 */
function listenForChanges(): void {
  if (lifecycle.started) {
    return;
  }
  lifecycle.started = true;
  for (const [event, handler] of events) {
    document.addEventListener(event, handler);
  }
}

/**
 * Resolves with an answer, reading only when the store has never had one and no read runs. A
 * failed read is an answer: only `refresh()`, a sign-out or the configuration reads again.
 *
 * @returns The newest snapshot. It never rejects.
 */
function ensureAnswer(): Promise<ZitadelSessionSnapshot> {
  listenForChanges();
  const current = $session.value ?? loading;
  const answered = current.status !== "loading";
  if (!answered && !reads.current) {
    read();
  }
  return newestAnswer();
}

/**
 * The page's session store. Components share it: every call returns the same store.
 *
 * On a server, and in a runtime with no `document` such as React Native, it returns a store that
 * reads nothing and stays `loading`.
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
  if (typeof window === "undefined" || typeof document === "undefined") {
    return serverStore;
  }
  return browserStore;
}

/**
 * The store that a server gets: it reads nothing, keeps no state and renders `loading`.
 */
const serverStore: ZitadelSessionStore = {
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
 * The store that a browser gets: the page's one session read, shared by every component.
 */
const browserStore: ZitadelSessionStore = {
  getSnapshot: () => $session.value ?? loading,
  getServerSnapshot: () => loading,
  subscribe: (listener) => {
    const stop = $session.listen(listener);
    handOver(listener, $session.value ?? loading);
    void ensureAnswer();
    return stop;
  },
  refresh: () => {
    listenForChanges();
    read();
    return newestAnswer();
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
 * The current session snapshot, read without starting a read.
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
