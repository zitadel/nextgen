import { DEFAULT_PROXY_PATH } from "@zitadel/api/config";
import { apiBaseUrl } from "@zitadel/api/runtime/base-url";
import { atom } from "nanostores";

import { getZitadelConfig, type ZitadelProject } from "../config.js";

/**
 * How long a store keeps its answer after the last holder lets go, in milliseconds.
 */
const CLEAR_DELAY_MS = 1000;

/**
 * What every resource snapshot carries besides its own answer.
 *
 * `isRefreshing` is `true` while a read runs over an earlier answer, and `false` otherwise.
 */
export interface ResourceSnapshot {
  readonly isRefreshing: boolean;
}

/**
 * A resource snapshot that can report why its latest read failed.
 *
 * @typeParam E - The failure, as plain data.
 */
export interface FailableSnapshot<E> extends ResourceSnapshot {
  readonly error: E | null;
}

/**
 * Why a store reads: `first` for the read that a subscriber or a wait starts on a store without an
 * answer, and `refresh` for every other read: the one `refresh` starts, and the one a subscriber or
 * a wait starts again when the store's answer may not be kept.
 */
export type ResourceReadCause = "first" | "refresh";

/**
 * The part of a resource store that a framework SDK binds a hook to.
 *
 * Every store that the resource functions of `@zitadel/sdk-core/session` return, such as
 * `sessionStore()`, has this shape, so one binding per framework serves every resource. It follows
 * the contract of an external store: `subscribe` and `getSnapshot` drive the framework's
 * reactivity, and `getServerSnapshot` is what a server renders and what hydration starts from.
 *
 * @typeParam S - The snapshot of the resource.
 */
export interface BindableStore<S> {
  /**
   * Returns the current snapshot.
   */
  getSnapshot: () => S;
  /**
   * Returns the snapshot to render on a server and to hydrate from.
   */
  getServerSnapshot: () => S;
  /**
   * Listens for snapshot changes and returns the function that stops listening.
   *
   * @param listener - The function to call after each change.
   */
  subscribe: (listener: () => void) => () => void;
  /**
   * Reads the resource again and resolves with the snapshot of the newest read.
   */
  refresh: () => Promise<S>;
}

/**
 * One resource read, shared by everything that subscribes to it.
 *
 * It follows the contract of an external store, so a framework binds its reactivity to
 * `subscribe` and `getSnapshot`, and uses `getServerSnapshot` for what a server renders and what
 * hydration starts from.
 *
 * A store reads when it has no answer and something subscribes, refreshes or waits, and it reads
 * again only on `refresh`. A store that holds an answer keeps it, even when the configuration it
 * read from changes, until `refresh` replaces it or the store forgets it.
 */
export interface ResourceStore<S extends ResourceSnapshot> extends BindableStore<S> {
  /**
   * Returns the current snapshot.
   *
   * It returns the same object until the snapshot changes.
   */
  getSnapshot: () => S;
  /**
   * Returns the snapshot to render on a server and to hydrate from: always the initial snapshot.
   */
  getServerSnapshot: () => S;
  /**
   * Listens for snapshot changes and returns the function that stops listening.
   *
   * It never calls the listener before it returns: a change that the subscription itself makes,
   * such as a read that answers at once, reaches the new listener in a microtask. The first
   * subscriber starts the read. Each call adds one subscription, even for a function
   * that already listens, and its returned function removes only that one. The answer stays for
   * 1000 ms after the last subscription ends and is then forgotten, so a later subscriber reads
   * again. A subscriber that comes within that time keeps the answer, and the 1000 ms start again
   * when it leaves.
   *
   * @param listener - The function to call after each change.
   */
  subscribe: (listener: () => void) => () => void;
  /**
   * Reads the resource again.
   *
   * It resolves with the snapshot of the newest read, and never rejects. It holds the store while
   * it reads, and without subscribers the answer stays for 1000 ms after the read finishes and is
   * then forgotten.
   */
  refresh: () => Promise<S>;
  /**
   * Resolves with the first snapshot that has an answer.
   *
   * It never rejects. It holds the store while it waits, like `refresh`. A snapshot that the store
   * may not keep is no answer for it: it reads again, as a subscriber would. On a server it resolves
   * at once with the initial snapshot.
   */
  settled: () => Promise<S>;
}

/**
 * What a resource store needs to know about its resource.
 */
export interface ResourceStoreOptions<S extends ResourceSnapshot> {
  /**
   * The snapshot before any answer has arrived. It is also what a server renders.
   */
  initial: S;
  /**
   * Tells whether a snapshot holds an answer, which ends the initial `loading` period.
   *
   * @param snapshot - The snapshot to check.
   * @returns Whether the snapshot holds an answer.
   */
  hasAnswer: (snapshot: S) => boolean;
  /**
   * Reads the resource and returns the snapshot that the read leads to.
   *
   * It must never reject: a failed read returns a snapshot that reports the failure. A read that
   * can answer at once returns the snapshot itself, which the store publishes before it returns.
   * A read that throws before it returns, or returns a promise that rejects, is reported to the
   * console and leaves the snapshot as it was, with `isRefreshing` cleared, so the store's promises
   * still resolve.
   *
   * @param previous - The snapshot before the read, so a failed read can keep the last answer.
   * @param cause - Whether the read starts the store or refreshes it.
   * @returns The snapshot of the read.
   */
  read: (previous: S, cause: ResourceReadCause) => S | Promise<S>;
  /**
   * Tells whether the store may keep a snapshot for a later subscriber.
   *
   * A snapshot it may not keep, such as a read that found no project, is read again on the next
   * subscribe or wait, so a subscriber that comes after the cause was fixed gets a new answer. A
   * subscriber that comes while a read runs waits for that read instead of starting another.
   * Holders that are current keep seeing the snapshot until that read answers.
   *
   * @param snapshot - The snapshot to check.
   * @returns Whether a later subscriber may get the snapshot without a new read.
   * @defaultValue A function that keeps every snapshot.
   */
  retains?: (snapshot: S) => boolean;
  /**
   * Follows another source while the store is active.
   *
   * The store calls it right after it starts its first read, and again each time a holder comes back
   * to a store that is active. It calls the function it returns when the last holder leaves, so the
   * store follows only while something holds it. When the function throws on the first read, the store
   * forgets the read it started and lets go of the caller's hold and listener. `subscribe` then
   * rethrows, while `refresh` and `settled` report the failure to the console and resolve with the
   * current snapshot. When it throws on a later hold, the store reports the error and keeps its answer
   * without following. Each snapshot passed to `publish` becomes the store's snapshot at once.
   *
   * @param publish - Publishes a snapshot of the source.
   * @returns The function that stops following.
   */
  follow?: (publish: (snapshot: S) => void) => () => void;
}

/**
 * The clear timers that are pending on this page, so that a test can cancel them.
 */
/**
 * What the module tracks about a store that {@link createResourceStore} created.
 */
interface StoreTracking {
  /**
   * Returns how many subscriptions, refreshes and waits hold the store.
   */
  readonly holders: () => number;
  /**
   * The functions to call when the store, with no holder left, forgets its answer.
   */
  readonly forgotten: Set<() => void>;
  /**
   * The functions to call when a store that forgot its answer starts reading again.
   */
  readonly revived: Set<() => void>;
}

/**
 * The tracking of every store that {@link createResourceStore} created, by store.
 */
const trackedStores = new WeakMap<object, StoreTracking>();

/**
 * Returns how many subscriptions, refreshes and waits hold a store at this moment.
 *
 * @param store - A store that {@link createResourceStore} created.
 * @returns The number of holders, or `0` for an object that no resource store created.
 * @internal
 */
export function holdersOf(store: object): number {
  return trackedStores.get(store)?.holders() ?? 0;
}

/**
 * Calls a function each time a store forgets its answer while nothing holds it, which leaves the
 * store with no holder and back at its initial snapshot.
 *
 * @param store - A store that {@link createResourceStore} created; any other object is ignored.
 * @param listener - The function to call.
 * @internal
 */
export function whenForgotten(store: object, listener: () => void): void {
  trackedStores.get(store)?.forgotten.add(listener);
}

/**
 * Calls a function each time a store starts reading again after it forgot its answer, so a holder
 * of the old store can register it again.
 *
 * @param store - A store that {@link createResourceStore} created; any other object is ignored.
 * @param listener - The function to call.
 * @internal
 */
function whenRevived(store: object, listener: () => void): void {
  trackedStores.get(store)?.revived.add(listener);
}

/**
 * Creates a store for one resource.
 *
 * The store keeps its snapshot in a nanostores atom. Reads can overlap, but only the newest one
 * publishes: an older read that a newer one overtakes is dropped.
 * Concurrent refreshes resolve with the newest answer, and the listeners are notified once per
 * change. A listener that throws neither stops the others nor rejects the read that published,
 * because {@link ResourceStore.refresh} never rejects: the failure is reported to the console and
 * the read carries on.
 *
 * Subscriptions, refreshes and waits hold the store. When the last holder lets go, one timer
 * starts, and when it fires after 1000 ms the store forgets its answer and drops
 * any read still running. A new holder cancels the timer, so a store has at most one timer and an
 * earlier timer never clears a later answer.
 *
 * @param options - What the resource reads and when it has an answer.
 * @returns The store.
 */
export function createResourceStore<S extends ResourceSnapshot>(
  options: ResourceStoreOptions<S>,
): ResourceStore<S> {
  const { initial, hasAnswer, read: readOnce, follow, retains } = options;
  const $snapshot = atom<S>(initial);
  /**
   * Whether the store reads or holds an answer.
   */
  let active = false;
  /**
   * Counts the subscriptions, refreshes and waits that hold the store.
   */
  let holders = 0;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let unfollow: (() => void) | undefined;
  let following = false;
  /**
   * Counts reads, so an answer that a later read overtook, or that arrives after the store
   * forgot its read, is dropped.
   */
  let generation = 0;
  /**
   * Whether the newest read has not answered yet.
   */
  let reading = false;
  /**
   * Resolves with the snapshot of the newest read.
   */
  let latest: Promise<S> = Promise.resolve(initial);
  /**
   * The functions to call when the store forgets its answer while nothing holds it.
   */
  const forgotten = new Set<() => void>();
  /**
   * The functions to call when the store starts again after it forgot its answer.
   */
  const revived = new Set<() => void>();

  function publish(snapshot: S): void {
    $snapshot.set(Object.freeze(snapshot) as S);
  }

  function read(cause: ResourceReadCause): Promise<S> {
    const started = ++generation;
    let result: S | Promise<S>;
    try {
      result = readOnce($snapshot.value, cause);
    } catch (error) {
      console.error(error);
      const current = $snapshot.value;
      result = current.isRefreshing ? { ...current, isRefreshing: false } : current;
    }
    if (!(result instanceof Promise)) {
      reading = false;
      // Record the answer before publishing, so a subscriber that starts a newer read during the
      // publish keeps its read as the latest one.
      const recorded = Promise.resolve(result);
      latest = recorded;
      publish(result);
      if (latest === recorded) {
        latest = Promise.resolve($snapshot.value);
      }
      return latest;
    }
    reading = true;
    const answer: Promise<S> = result.then(
      (snapshot) => {
        if (started === generation) {
          reading = false;
          // A followed store keeps its snapshot current through follow, which may already hold a newer
          // answer than this read carries, so the read's answer must not overwrite it.
          if (follow && following) {
            return $snapshot.value;
          }
          publish(snapshot);
          // A subscriber that the publish runs may have started a newer read: wait for that one.
          if (started === generation) {
            return snapshot;
          }
        }
        return latest === answer ? $snapshot.value : latest;
      },
      (error: unknown) => {
        console.error(error);
        if (started === generation) {
          reading = false;
          const current = $snapshot.value;
          if (!(follow && following)) {
            publish(current.isRefreshing ? { ...current, isRefreshing: false } : current);
          }
          if (started === generation) {
            return $snapshot.value;
          }
        }
        return latest === answer ? $snapshot.value : latest;
      },
    );
    // Record this read before the busy snapshot is published: a subscriber that the publish runs may
    // start a newer read, which must stay the one that the callers below wait for.
    latest = answer;
    const current = $snapshot.value;
    if (hasAnswer(current) && !current.isRefreshing) {
      publish({ ...current, isRefreshing: true });
    }
    return latest;
  }

  function start(cause: ResourceReadCause): Promise<S> {
    if (active) {
      return latest;
    }
    active = true;
    for (const listener of revived) {
      listener();
    }
    const first = read(cause);
    try {
      resume();
    } catch (error) {
      clear();
      throw error;
    }
    return first;
  }

  /**
   * Tells whether a later subscriber or wait may get a snapshot without a new read.
   *
   * @param snapshot - The snapshot to check.
   * @returns Whether the store keeps the snapshot.
   */
  function kept(snapshot: S): boolean {
    return retains ? retains(snapshot) : true;
  }

  /**
   * Starts the read that a subscriber or a wait needs, or returns the one that runs.
   *
   * It starts the store when it is not active, and reads again when the snapshot is one the store
   * may not keep and no read runs.
   *
   * @returns The read the caller waits for.
   */
  function ensureRead(): Promise<S> {
    if (!active) {
      return start("first");
    }
    if (!reading && !kept($snapshot.value)) {
      return read("refresh");
    }
    return latest;
  }

  function cancelClear(): void {
    if (timer !== undefined) {
      clearTimeout(timer);
      timer = undefined;
    }
  }

  function clear(): void {
    timer = undefined;
    active = false;
    reading = false;
    generation++;
    pause();
    latest = Promise.resolve(initial);
    $snapshot.set(initial);
    if (holders === 0) {
      for (const listener of forgotten) {
        listener();
      }
    }
  }

  /**
   * Starts following the other source, when the store is active and not following it yet.
   *
   * The store follows only while something holds it, so a source that this store derives from is
   * held for as long as this store is, and its own retention window starts when that hold ends.
   */
  function resume(): void {
    if (following || !active || !follow) {
      return;
    }
    unfollow = follow(publish);
    following = true;
  }

  /**
   * Stops following the other source, when the store is following it.
   */
  function pause(): void {
    if (!following) {
      return;
    }
    following = false;
    unfollow?.();
    unfollow = undefined;
  }

  function hold(): void {
    holders++;
    cancelClear();
    if (holders === 1 && active) {
      try {
        resume();
      } catch (error) {
        console.error(error);
      }
    }
  }

  function release(): void {
    holders--;
    if (holders === 0 && active) {
      cancelClear();
      pause();
      timer = setTimeout(clear, CLEAR_DELAY_MS);
    }
  }

  function holdWhile(run: () => Promise<S>): Promise<S> {
    hold();
    let running: Promise<S>;
    try {
      running = run();
    } catch (error) {
      release();
      console.error(error);
      return Promise.resolve($snapshot.value);
    }
    running.then(release, release);
    return running;
  }

  const store: ResourceStore<S> = {
    getSnapshot: () => $snapshot.value,
    getServerSnapshot: () => initial,
    subscribe(listener) {
      const notify = (): void => {
        try {
          listener();
        } catch (error) {
          console.error(error);
        }
      };
      const before = $snapshot.value;
      hold();
      try {
        void ensureRead();
      } catch (error) {
        release();
        throw error;
      }
      let listening = true;
      let missed = $snapshot.value !== before;
      const unlisten = $snapshot.listen(() => {
        missed = false;
        notify();
      });
      if (missed) {
        queueMicrotask(() => {
          if (listening && missed) {
            missed = false;
            notify();
          }
        });
      }
      return () => {
        if (!listening) {
          return;
        }
        listening = false;
        unlisten();
        release();
      };
    },
    refresh() {
      return holdWhile(() => {
        return active ? read("refresh") : start("refresh");
      });
    },
    settled() {
      const snapshot = $snapshot.value;
      if (hasAnswer(snapshot) && kept(snapshot)) {
        return Promise.resolve(snapshot);
      }
      return holdWhile(ensureRead);
    },
  };
  trackedStores.set(store, {
    holders: () => holders,
    forgotten,
    revived,
  });
  return store;
}

/**
 * Builds the snapshot of a failed read that keeps the last answer.
 *
 * A failed read keeps the last answer and reports the failure beside it, so signed-in chrome does
 * not disappear on a transient failure. Without an answer to keep, the failure is the snapshot.
 *
 * @param previous - The snapshot before the read.
 * @param keeps - Tells whether a snapshot holds an answer worth keeping.
 * @param failure - The snapshot to use when there is no answer to keep; its error is reported.
 * @returns The new snapshot.
 */
export function keepLastAnswer<E, S extends FailableSnapshot<E>>(
  previous: S,
  keeps: (snapshot: S) => boolean,
  failure: S,
): S {
  if (keeps(previous)) {
    return { ...previous, error: failure.error, isRefreshing: false };
  }
  return failure;
}

/**
 * Which project a resource store reads.
 *
 * The properties mirror the project props of the widgets. All of them are optional, because each
 * falls back to what `configureZitadel` configured on the page.
 *
 * @example
 * ```ts
 * const options: ZitadelResourceOptions = { projectId: "296547382910273" };
 * ```
 */
export interface ZitadelResourceOptions {
  /**
   * The project handle that `configureZitadel` returned.
   *
   * It wins over {@link ZitadelResourceOptions.projectId} and
   * {@link ZitadelResourceOptions.proxyPath}.
   */
  project?: ZitadelProject;
  /**
   * The project id to read for.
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
 * The project and proxy path that a set of options resolves to at this moment.
 */
export interface ResolvedResourceProject {
  /**
   * The project id, or an empty string when none is known.
   */
  readonly projectId: string;
  /**
   * The proxy path as given, before it is checked or normalized.
   */
  readonly proxyPath: string;
}

/**
 * Resolves the project and proxy path of a set of options against `configureZitadel` now.
 *
 * The project handle wins over the flat options, which win over what `configureZitadel`
 * configured. The proxy path falls back to "/__nextgen".
 *
 * @param options - The options as passed.
 * @returns The project id and the proxy path that the options resolve to now.
 */
export function resolveResourceProject(options: ZitadelResourceOptions): ResolvedResourceProject {
  const configured = getZitadelConfig();
  const proxyPath = options.project?.proxyPath ?? options.proxyPath ?? configured?.proxyPath;
  return {
    projectId: options.project?.projectId || options.projectId || configured?.projectId || "",
    proxyPath: proxyPath ?? DEFAULT_PROXY_PATH,
  };
}

/**
 * What a keyed resource needs: the store a server gets, and how to create a browser store.
 */
export interface KeyedResourceOptions<H extends object> {
  /**
   * The store a server gets: it reads nothing, keeps no state and renders the initial snapshot.
   */
  server: H;
  /**
   * Creates the browser store for one set of options.
   *
   * @param options - The options as passed.
   * @returns The store.
   */
  create: (options: ZitadelResourceOptions) => H;
  /**
   * Builds the key that two option values must share to get the same store.
   *
   * Options with the same key share the store created for the first of them, so a key that leaves
   * out an option makes that option's later values unread. It runs on every lookup, so a key that
   * reads `configureZitadel` follows the configuration at that moment.
   *
   * @param options - The options as passed.
   * @returns The key of the store for the options.
   * @defaultValue {@link keyOfOptions}, which keys on the project id the options resolve to at the
   * lookup.
   */
  keyOf?: (options: ZitadelResourceOptions) => string;
  /**
   * Runs for every handle that something holds when the page announces a sign-out with the
   * `zitadel-signout` event.
   *
   * A handle that nothing subscribes to, refreshes or waits on is skipped, so a sign-out reads only
   * what the page shows. A handle counts as held only when {@link createResourceStore} created it.
   *
   * A promise it returns that rejects is reported to the console, so a failed sign-out read never
   * leaves an unhandled rejection.
   *
   * @param handle - A handle that the keyed resource created and that something holds.
   * @returns Nothing, or a promise that settles when the handler is done; any other value is
   * ignored.
   */
  onSignout?: (handle: H) => unknown;
}

/**
 * Builds the default key of a keyed resource from the project the options resolve to now.
 *
 * @param options - The options as passed.
 * @returns The key, which differs whenever the resolved project id differs.
 */
function keyOfOptions(options: ZitadelResourceOptions): string {
  return resolveResourceProject(options).projectId;
}

/**
 * The sign-out handlers of a page, and whether the page listens for the sign-out event.
 */
interface SignoutRegistry {
  /**
   * Whether the page's `zitadel-signout` listener is added.
   */
  listening: boolean;
  /**
   * The handlers that the listener runs, one per keyed resource with an `onSignout`.
   */
  readonly handlers: Set<() => void>;
}

/**
 * The key of the page's sign-out registry on `globalThis`.
 */
const SIGNOUT_REGISTRY = Symbol.for("@zitadel/sdk-core/signout");

/**
 * The page's sign-out registry.
 *
 * It lives on `globalThis` under a registered symbol, so that two loads of this module on one page,
 * such as two bundled copies, share one listener and one set of handlers.
 */
const signout: SignoutRegistry = pageSignoutRegistry();

/**
 * Returns the page's sign-out registry, and creates it on the first call on a page.
 *
 * @returns The registry that every load of this module on the page shares.
 */
function pageSignoutRegistry(): SignoutRegistry {
  const page = globalThis as Record<symbol, SignoutRegistry | undefined>;
  const existing = page[SIGNOUT_REGISTRY];
  if (existing) {
    return existing;
  }
  const created: SignoutRegistry = { listening: false, handlers: new Set() };
  page[SIGNOUT_REGISTRY] = created;
  return created;
}

/**
 * Adds the page's `zitadel-signout` listener, once per page.
 *
 * The flag is set when the listener is added, so a second call, or a second load of this module,
 * adds none. Where no `document` exists it adds nothing.
 *
 * @internal
 */
export function listenForSignout(): void {
  if (signout.listening || typeof document === "undefined") {
    return;
  }
  document.addEventListener("zitadel-signout", () => {
    for (const handler of signout.handlers) {
      handler();
    }
  });
  signout.listening = true;
}

listenForSignout();

/**
 * Tells whether the code runs in a browser page.
 *
 * A browser page defines both `window` and `document`. A server runtime may define one of them,
 * such as a `window` shim, so it takes the server path unless it defines both.
 *
 * @returns `true` when both `window` and `document` exist, `false` otherwise.
 * @internal
 */
export function isBrowser(): boolean {
  return typeof window !== "undefined" && typeof document !== "undefined";
}

/**
 * Creates the function that returns one store per set of options.
 *
 * Each call resolves the options against `configureZitadel` at that moment and keys the handle on
 * the resolved project id, so a framework that calls the function again on every render gets a
 * stable object, and `{}` and `{ projectId }` share one handle when `projectId` is the configured
 * one. A handle has one proxy path: a call that resolves to the same key with another proxy path
 * throws an error. On a server it returns the server store, which reads nothing.
 *
 * A handle that {@link createResourceStore} created is dropped once its store forgets its answer
 * with nothing holding it. A handle that nothing ever held stays in the map until the page ends. The
 * next call for a forgotten key gets a new handle; a holder that kept the old one can still use it.
 *
 * @param options - The server store, how to create a browser store, and optionally how to key it.
 * @returns The function that returns the store for the options as passed.
 */
export function createKeyedResource<H extends object>(
  options: KeyedResourceOptions<H>,
): (resourceOptions?: ZitadelResourceOptions) => H {
  const handles = new Map<
    string,
    { readonly handle: H; readonly options: ZitadelResourceOptions }
  >();
  /**
   * Every handle this function created that has not forgotten its answer, so that a sign-out reaches
   * a handle that a holder registered again, even when another handle now holds its key.
   */
  const live = new Set<H>();
  if (options.onSignout) {
    const onSignout = options.onSignout;
    signout.handlers.add(() => {
      for (const handle of live) {
        if (holdersOf(handle) > 0) {
          Promise.resolve(onSignout(handle)).then(undefined, (error: unknown) => {
            console.error(error);
          });
        }
      }
    });
  }
  /**
   * Hands a handle that was made before configuration to the key its project resolves to now, so a
   * lookup after configureZitadel() shares it instead of creating a second store for the same project.
   *
   * @param key - The key that the lookup resolved to.
   * @returns The adopted handle, or `undefined` when no unresolved handle belongs to the key.
   */
  function adoptUnresolved(
    key: string,
  ): { readonly handle: H; readonly options: ZitadelResourceOptions } | undefined {
    const pending = handles.get("");
    if (
      pending === undefined ||
      key === "" ||
      resolveResourceProject(pending.options).projectId !== key
    ) {
      return undefined;
    }
    handles.delete("");
    handles.set(key, pending);
    return pending;
  }

  return (resourceOptions = {}) => {
    if (!isBrowser()) {
      return options.server;
    }
    const key = (options.keyOf ?? keyOfOptions)(resourceOptions);
    const { proxyPath } = resolveResourceProject(resourceOptions);
    const shared = handles.get(key) ?? adoptUnresolved(key);
    if (shared) {
      // Compare the paths that each options resolve to under the current configuration, not the
      // path the handle was created with, so a handle made before configureZitadel() still matches.
      const sharedPath = resolveResourceProject(shared.options).proxyPath;
      if (!samePath(sharedPath, proxyPath)) {
        throw new Error(
          `The shared store for this project reads through "${sharedPath}", not "${proxyPath}". Pass the same proxy path everywhere, or set it once with configureZitadel().`,
        );
      }
      return shared.handle;
    }
    const handle = options.create({
      project: resourceOptions.project,
      projectId: resourceOptions.projectId,
      proxyPath: resourceOptions.proxyPath,
    });
    // A copy, so a caller that later changes its own object cannot change the options this handle reads.
    const created = { handle, options: { ...resourceOptions } };
    handles.set(key, created);
    live.add(handle);
    whenForgotten(handle, () => {
      live.delete(handle);
      if (handles.get(key) === created) {
        handles.delete(key);
      }
    });
    whenRevived(handle, () => {
      live.add(handle);
      if (!handles.has(key)) {
        handles.set(key, created);
      }
    });
    return handle;
  };
}

/**
 * Tells whether two proxy paths read the same URL. Values that are not strings are compared as they
 * are, so a bad option is reported as it was passed, never as a normalization error.
 *
 * @param left - One proxy path, as resolved.
 * @param right - The other proxy path, as resolved.
 * @returns Whether the two paths are the same, after the trailing slashes and API prefix are dropped.
 */
function samePath(left: unknown, right: unknown): boolean {
  if (left === right) {
    return true;
  }
  if (typeof left !== "string" || typeof right !== "string") {
    return false;
  }
  return apiBaseUrl(left) === apiBaseUrl(right);
}
