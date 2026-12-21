import { refreshOn, Store, type StoreSnapshot } from "@zitadel/components/session";
import { onMount } from "nanostores";

import { ZITADEL_CONFIGURED_EVENT, type ZitadelProject } from "../config.js";

/** The event the page fires after it saves a profile change, so the account stores read again. */
const ZITADEL_PROFILE_UPDATE_EVENT = "zitadel-profile-update";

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
 * reads again only on `refresh()` and once `configureZitadel()` supplies the project it lacked. A
 * failed read is an answer too: a later subscriber does not read again. A store whose definition
 * sets `mounted` is released once nothing subscribes, and its next subscriber reads again.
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
   * Where the configuration event arrives.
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
   * Shapes a snapshot before it is published, for example to keep an unchanged part of the previous
   * snapshot by reference. Unset, the snapshot is published as it is. The result is frozen.
   *
   * @param previous - The snapshot the store holds.
   * @param next - The snapshot about to be published.
   * @returns The snapshot to publish.
   */
  readonly published?: (previous: S, next: S) => S;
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
 * What a store's read throws when `configureZitadel()` has not run yet.
 */
class NoProjectError extends Error {
  /**
   * Names the error, so a log line says what it is.
   */
  constructor() {
    super("configureZitadel() has not run on this page.");
    this.name = "NoProjectError";
  }
}

/**
 * Whether two snapshots of the underlying store hold the same answer, ignoring whether it is being
 * read again.
 *
 * @param a - One snapshot.
 * @param b - The other.
 * @returns `true` for the same status, data and error.
 */
function sameAnswer<T>(a: StoreSnapshot<T>, b: StoreSnapshot<T>): boolean {
  return a.status === b.status && a.data === b.data && a.error === b.error;
}

/**
 * Says why a read gave no answer.
 *
 * @param error - What the read threw.
 * @returns The failure a definition shapes into a snapshot.
 */
function failureOf(error: unknown): ZitadelStoreFailure {
  if (error instanceof NoProjectError) {
    return { reason: "no_project" };
  }
  return {
    reason: "read_failed",
    error,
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
  const store = new Store<S>(async () => {
    const project = source.config();
    if (!project?.projectId) {
      throw new NoProjectError();
    }
    return definition.read(project);
  });
  let shown: { readonly from: StoreSnapshot<S>; readonly view: S } | null = null;

  function current(): S {
    const from = store.snapshot.value;
    if (from === undefined) {
      return definition.loading;
    }
    if (shown === null || !sameAnswer(shown.from, from)) {
      shown = {
        from,
        view: viewOf(from, shown?.view ?? definition.loading),
      };
    }
    return shown.view;
  }

  function viewOf(from: StoreSnapshot<S>, previous: S): S {
    if (from.status === "loading") {
      return definition.loading;
    }
    let answer: S;
    if (from.status === "ready") {
      answer = from.data;
    } else {
      answer = definition.failed(previous, failureOf(from.error));
    }
    const shaped = definition.published ? definition.published(previous, answer) : answer;
    Object.freeze(shaped);
    return shaped;
  }

  refreshOn(store, (signal) => {
    const onConfigured = (): void => {
      if (store.snapshot.value?.error instanceof NoProjectError) {
        signal();
      }
    };
    source.events.addEventListener(ZITADEL_CONFIGURED_EVENT, onConfigured);
    source.events.addEventListener(ZITADEL_PROFILE_UPDATE_EVENT, signal);
    return () => {
      source.events.removeEventListener(ZITADEL_CONFIGURED_EVENT, onConfigured);
      source.events.removeEventListener(ZITADEL_PROFILE_UPDATE_EVENT, signal);
    };
  });
  if (definition.mounted) {
    const mounted = definition.mounted;
    onMount(store.snapshot, () => {
      const released = mounted();
      return () => {
        store.reset();
        released();
      };
    });
  }

  return {
    getSnapshot: current,
    getServerSnapshot: () => definition.loading,
    subscribe: (listener) => {
      let told = current();
      const stop = store.snapshot.listen(() => {
        const next = current();
        if (next !== told) {
          told = next;
          handOver(listener, next);
        }
      });
      handOver(listener, told);
      return stop;
    },
    refresh: async () => {
      await store.refresh();
      return current();
    },
    settled: async () => {
      await store.settled();
      return current();
    },
  };
}
