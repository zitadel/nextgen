import { ZITADEL_SESSION_STALE_EVENT, type ZitadelSessionStaleDetail } from "@zitadel/api/config";
import { atom, onMount } from "nanostores";

import {
  ZITADEL_CONFIGURED_EVENT,
  ZITADEL_SESSION_CHANGED_EVENT,
  type ZitadelProject,
} from "../config.js";

/**
 * The least a store's snapshot holds: where its read stands. `loading` means no answer has arrived.
 *
 * @internal
 */
export interface ZitadelStoreSnapshot {
  /**
   * Where the read stands; `loading` until the first answer.
   */
  readonly status: string;
}

/**
 * One shared browser read: its answer, and the ways to read it again.
 *
 * The store reads when something first subscribes and keeps the answer for the store's life. It
 * reads again only on `refresh()`; on sign-out, when another tab of the site signs in or out with
 * the components or `signOut()`, and when the Back button restores the page, unless its definition
 * opts out; and once `configureZitadel()` supplies the project it lacked. A failed read is an answer too: a later
 * subscriber does not read again. A store whose definition sets `mounted` is released once nothing
 * subscribes, and its next subscriber reads again. Other tabs and the Back button reach it only
 * on a page that loads `@zitadel/components`, which fires the event it reads on.
 *
 * @typeParam S - The snapshot the store holds.
 * @internal
 */
export interface ZitadelStore<S extends ZitadelStoreSnapshot> {
  /**
   * Returns the current snapshot. The same object is returned until the snapshot changes.
   *
   * @returns The current snapshot.
   */
  readonly getSnapshot: () => S;
  /**
   * Returns the snapshot to render on a server and to hydrate from: always `loading`.
   *
   * @returns The `loading` snapshot.
   */
  readonly getServerSnapshot: () => S;
  /**
   * Calls the listener at once with the current snapshot, then after each change, as a Svelte store
   * does, and returns the function that stops listening.
   *
   * @param listener - Called with the snapshot after each change.
   * @returns The function that stops listening.
   */
  readonly subscribe: (listener: (snapshot: S) => void) => () => void;
  /**
   * Reads again and resolves with the answer of the newest read. An answer from a read that began
   * earlier is never shown. It never rejects.
   *
   * @returns The snapshot of the newest read.
   */
  readonly refresh: () => Promise<S>;
  /**
   * Resolves with the newest answer once no read is running, reading one if needed. It never rejects.
   *
   * @returns The newest snapshot.
   */
  readonly settled: () => Promise<S>;
}

/**
 * Where a store reads its project and hears the page's events.
 *
 * A page's store reads `configureZitadel()` and listens on `document`. A test builds a store of its
 * own with its own configuration and an `EventTarget` of its own, so no two stores share an answer.
 *
 * @internal
 */
export interface ZitadelStoreSource {
  /**
   * Returns the project to read for, or `null` when none is known yet.
   *
   * @returns The project, or `null`.
   */
  readonly config: () => ZitadelProject | null;
  /**
   * Where the sign-out, session change and configuration events arrive.
   */
  readonly events: EventTarget;
}

/**
 * Why a read gave no answer: no project was known yet, or the read itself failed.
 *
 * @internal
 */
export type ZitadelStoreFailure =
  | {
      /**
       * No project id is known, because `configureZitadel()` has not run.
       */
      readonly reason: "no_project";
    }
  | {
      /**
       * The read ran and failed.
       */
      readonly reason: "read_failed";
      /**
       * What the read failed with.
       */
      readonly error: unknown;
    };

/**
 * What one kind of store reads and how it shapes its snapshots. The store's engine, the same for
 * every kind, decides when to read, which read wins, and when to publish.
 *
 * @typeParam S - The snapshot the store holds.
 * @internal
 */
export interface ZitadelStoreDefinition<S extends ZitadelStoreSnapshot> {
  /**
   * The snapshot before any answer, which is also what a server renders. Its `status` is `loading`.
   */
  readonly loading: S;
  /**
   * Runs one read for a known project and resolves with the snapshot of its answer. A rejection
   * becomes a `read_failed` failure.
   *
   * @param project - The configured project.
   * @returns The snapshot of the answer.
   */
  readonly read: (project: ZitadelProject) => Promise<S>;
  /**
   * Builds the snapshot of a failed read from the snapshot the store holds.
   *
   * @param previous - The snapshot the store holds when the read fails.
   * @param failure - Why the read gave no answer.
   * @returns The snapshot to publish.
   */
  readonly failed: (previous: S, failure: ZitadelStoreFailure) => S;
  /**
   * Builds the snapshot to show while a read runs over an earlier answer. Unset, the store shows the
   * earlier answer unchanged; returning `previous` itself publishes nothing.
   *
   * @param previous - The answer the store holds.
   * @returns The snapshot to publish while the read runs.
   */
  readonly refreshing?: (previous: S) => S;
  /**
   * Shapes a snapshot before it is published, for example to keep an unchanged part of the previous
   * snapshot by reference. Unset, the snapshot is published as it is. The result is frozen.
   *
   * @param previous - The snapshot the store holds.
   * @param next - The snapshot about to be published.
   * @returns The snapshot to publish.
   */
  readonly published?: (previous: S, next: S) => S;
  /**
   * Whether the store hears `zitadel-signout`, `zitadel-session-changed` and `zitadel-session-stale`.
   * Unset, it does, as the session store does. A store that follows the session store instead sets
   * it to `false`.
   *
   * @defaultValue `true`
   */
  readonly readsOnSessionChange?: boolean;
  /**
   * Builds the snapshot to hold once the server has said that nobody is signed in. Set, the store
   * holds it on `zitadel-session-stale`, without a read; returning `previous` itself publishes
   * nothing. Unset, that event changes nothing.
   *
   * @param previous - The snapshot the store holds.
   * @returns The signed-out snapshot.
   */
  readonly signedOut?: (previous: S) => S;
  /**
   * Called when the store gains its first subscriber, and returns the function called when it is
   * released. Set, the store is released through nanostores' `onMount` once it has had no
   * subscriber for nanostores' unmount delay: it stops hearing the page's events, drops its answer
   * and any read still running, and its next subscriber reads again. Unset, the store is never
   * released and keeps its answer for the page, as the session store does. Reading a snapshot,
   * `refresh()` or `settled()` does not count as a subscriber.
   *
   * @returns The function called when the store is released.
   */
  readonly mounted?: () => () => void;
}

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
 * Hands a new subscriber the current snapshot, as a Svelte store does on subscribe. A subscriber that
 * throws is the subscriber's failure, not the store's, so it is logged and the subscription stands,
 * as it does for a later change.
 *
 * @param listener - The new subscriber.
 * @param snapshot - The current snapshot.
 */
function handOver<S>(listener: (snapshot: S) => void, snapshot: S): void {
  try {
    listener(snapshot);
  } catch (error) {
    console.error("[zitadel] a store subscriber threw:", error);
  }
}

/**
 * Whether this runtime is a browser page, with a `window` and a `document`. A server, and a runtime
 * with no `document` such as React Native, is not, and gets a store that reads nothing.
 *
 * @returns `true` on a browser page.
 *
 * @internal
 */
export function onPage(): boolean {
  return typeof window !== "undefined" && typeof document !== "undefined";
}

/**
 * Builds the store that a server gets: it reads nothing, keeps no state and renders `loading`.
 *
 * @typeParam S - The snapshot the store holds.
 * @param loading - The `loading` snapshot.
 * @returns A store that stays `loading`.
 *
 * @internal
 */
export function loadingStore<S extends ZitadelStoreSnapshot>(loading: S): ZitadelStore<S> {
  return {
    getSnapshot: () => loading,
    getServerSnapshot: () => loading,
    subscribe: (listener) => {
      handOver(listener, loading);
      return () => {};
    },
    refresh: () => Promise.resolve(loading),
    settled: () => Promise.resolve(loading),
  };
}

/**
 * Builds a store: one answer, read when something first subscribes and kept for the store's life.
 * Every shared browser read, the session and each account read, is a store built here.
 *
 * @typeParam S - The snapshot the store holds.
 * @param definition - What the store reads and how it shapes its snapshots.
 * @param source - Where the store reads its project and hears the page's events.
 * @returns A browser store.
 *
 * @internal
 *
 * @example
 * ```ts
 * const store = createStore(
 *   {
 *     loading: { status: "loading" },
 *     read: async (project) => ({ status: project.projectId }),
 *     failed: () => ({ status: "error" }),
 *   },
 *   { config: () => ({ projectId: "my-project", proxyPath: "/__nextgen" }), events: new EventTarget() },
 * );
 * ```
 */
export function createStore<S extends ZitadelStoreSnapshot>(
  definition: ZitadelStoreDefinition<S>,
  source: ZitadelStoreSource,
): ZitadelStore<S> {
  /**
   * The store's answer. Only a release, for a definition that sets `mounted`, drops it.
   */
  const $state = atom<S>(definition.loading);

  /**
   * Returns the snapshot the store holds. It reads the atom's value without `get()`, which would
   * count as a subscriber for a moment and so start the atom's mount and unmount.
   *
   * @returns The current snapshot.
   */
  function held(): S {
    return $state.value ?? definition.loading;
  }

  /**
   * The newest read.
   *
   * `generation` moves on with every read; a read publishes its answer only while its generation is
   * still the current one, so the newest read always wins. `startedAt` is when it started, as a
   * `performance.now()` timestamp, and `current` is that read while it runs. `failed` is whether it
   * failed, and `signedOutIfItFails` whether `signOut()` found no session while it ran.
   * `awaitingProject` is whether the answer held is that no project was known.
   */
  const reads: {
    generation: number;
    startedAt: number;
    failed: boolean;
    signedOutIfItFails: boolean;
    current?: Promise<void>;
    replaced: Replaced;
    awaitingProject: boolean;
  } = {
    generation: 0,
    startedAt: Number.NEGATIVE_INFINITY,
    failed: false,
    signedOutIfItFails: false,
    replaced: replacedSignal(),
    awaitingProject: false,
  };

  /**
   * Whether the store has started listening for the events that change its answer.
   */
  const lifecycle: { started: boolean } = { started: false };

  /**
   * Publishes a snapshot to every subscriber, shaped and frozen so no subscriber can change what
   * every other one reads.
   *
   * @param snapshot - The new snapshot.
   */
  function publish(snapshot: S): void {
    const previous = held();
    const shaped = definition.published ? definition.published(previous, snapshot) : snapshot;
    try {
      $state.set(Object.freeze({ ...shaped }));
    } catch (error) {
      // A subscriber threw. That is the subscriber's failure, not the read's: the answer stands, and
      // the read, `refresh()` and `settled()` go on as if it had not.
      console.error("[zitadel] a store subscriber threw:", error);
    }
  }

  /**
   * Drops the read that is running, if any: its answer is never published, and every caller waiting
   * on it moves on.
   */
  function dropRead(): void {
    reads.generation += 1;
    reads.replaced.wake();
    reads.replaced = replacedSignal();
    reads.current = undefined;
  }

  /**
   * Starts a read for the configured project, in place of any read still running.
   */
  function read(): void {
    dropRead();
    reads.startedAt = performance.now();
    reads.failed = false;
    reads.signedOutIfItFails = false;
    const generation = reads.generation;
    const answer = (snapshot: () => S, awaitingProject: boolean): void => {
      if (generation === reads.generation) {
        reads.awaitingProject = awaitingProject;
        publish(snapshot());
      }
    };
    const previous = held();
    // The read starts a microtask later, so it is registered as the newest read before any
    // subscriber hears of it, and a `settled()` called from that notification waits for its answer.
    const current: Promise<void> = Promise.resolve()
      .then(async (): Promise<void> => {
        try {
          const project = source.config();
          if (!project?.projectId) {
            answer(() => definition.failed(held(), { reason: "no_project" }), true);
            return;
          }
          const snapshot = await definition.read(project);
          answer(() => snapshot, false);
        } catch (error) {
          answer(() => {
            reads.failed = true;
            if (reads.signedOutIfItFails && definition.signedOut) {
              return definition.signedOut(held());
            }
            return definition.failed(held(), { reason: "read_failed", error });
          }, false);
        }
      })
      .finally(() => {
        if (reads.current === current) {
          reads.current = undefined;
        }
      });
    reads.current = current;
    if (previous.status !== "loading" && definition.refreshing) {
      const marked = definition.refreshing(previous);
      if (marked !== previous) {
        publish(marked);
      }
    }
  }

  /**
   * Resolves once no read runs any more, so with the answer of the newest read, however many reads
   * replace one another meanwhile.
   *
   * @returns The current snapshot once the newest read has answered. It never rejects.
   */
  async function newestAnswer(): Promise<S> {
    while (reads.current) {
      await Promise.race([reads.current, reads.replaced.promise]);
    }
    return held();
  }

  /**
   * Reads again once a project is known, when the store holds the answer that none was. A store that
   * started after `configureZitadel()` already read with the project, so the event, which fires a
   * moment after the call, would only repeat that read.
   */
  function readOnceConfigured(): void {
    if (reads.awaitingProject) {
      read();
    }
  }

  /**
   * Whether the store hears the events that mean the server's session changed.
   */
  const readsOnSessionChange = definition.readsOnSessionChange ?? true;

  /**
   * The events that mean the server's session changed. `zitadel-signout` fires once a sign-out in
   * this tab ended the session, and `zitadel-session-changed` once another tab signed in or out.
   * The components and `signOut()` fire them on the document.
   */
  const sessionEvents = ["zitadel-signout", ZITADEL_SESSION_CHANGED_EVENT] as const;

  /**
   * Holds the signed-out answer once `signOut()` found no session to end. The store does not read
   * for it: a read can fail, and a subscriber that calls `signOut()` on the failure would loop.
   *
   * It ignores the event for another project. A read that started after `signOut()` asked knows
   * more, because the user can sign in while `signOut()` waits for the server: its answer stands,
   * and only its failure means signed out.
   *
   * @param event - The stale event.
   */
  function holdSignedOut(event: Event): void {
    const { signedOut } = definition;
    const { detail } = event as CustomEvent<ZitadelSessionStaleDetail>;
    if (!signedOut || detail.projectId !== source.config()?.projectId) {
      return;
    }
    if (reads.startedAt > detail.askedAt && !reads.failed) {
      reads.signedOutIfItFails = reads.current !== undefined;
      return;
    }
    dropRead();
    const previous = held();
    const next = signedOut(previous);
    if (next !== previous) {
      publish(next);
    }
  }

  /**
   * Starts listening, once per store, for the events that change the answer. A sign-out fires once
   * the server has ended the session, the stale event once `signOut()` found no session to end, a
   * session change once another tab signed in or out, and the configuration event once a project is
   * known.
   * `zitadel-flow-complete` is not one of them: it fires before the sign-in is exchanged for the
   * session cookie, so a read then would answer signed out. The listeners stay until the store is
   * released, and a store that is never released keeps them for its life, so a sign-out is seen
   * even while nothing subscribes.
   */
  function listenForChanges(): void {
    if (lifecycle.started) {
      return;
    }
    lifecycle.started = true;
    if (readsOnSessionChange) {
      for (const type of sessionEvents) {
        source.events.addEventListener(type, read);
      }
      source.events.addEventListener(ZITADEL_SESSION_STALE_EVENT, holdSignedOut);
    }
    source.events.addEventListener(ZITADEL_CONFIGURED_EVENT, readOnceConfigured);
  }

  /**
   * Releases the store: it stops hearing the page's events, drops any read still running, so that
   * read's answer is never published, wakes every caller waiting on it, and goes back to `loading`,
   * so its next subscriber reads again as a new store would.
   */
  function release(): void {
    if (lifecycle.started) {
      lifecycle.started = false;
      for (const type of sessionEvents) {
        source.events.removeEventListener(type, read);
      }
      source.events.removeEventListener(ZITADEL_SESSION_STALE_EVENT, holdSignedOut);
      source.events.removeEventListener(ZITADEL_CONFIGURED_EVENT, readOnceConfigured);
    }
    dropRead();
    reads.awaitingProject = false;
    $state.set(definition.loading);
  }

  const mounted = definition.mounted;
  if (mounted) {
    onMount($state, () => {
      const released = mounted();
      return () => {
        release();
        released();
      };
    });
  }

  /**
   * Resolves with an answer, reading only when the store has never had one and no read runs. A
   * failed read is an answer: only `refresh()`, a sign-out that ended a session, another tab's sign-in or sign-out, a
   * page the Back button restores or the configuration reads again.
   *
   * @returns The newest snapshot. It never rejects.
   */
  function ensureAnswer(): Promise<S> {
    listenForChanges();
    const answered = held().status !== "loading";
    if (!answered && !reads.current) {
      read();
    }
    return newestAnswer();
  }

  return {
    getSnapshot: () => held(),
    getServerSnapshot: () => definition.loading,
    subscribe: (listener) => {
      const stop = $state.listen(listener);
      handOver(listener, held());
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
}
