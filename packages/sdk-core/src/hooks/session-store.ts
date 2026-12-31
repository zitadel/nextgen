import { Session, type SessionSnapshot } from "@zitadel/components/session";

import { getZitadelConfig, ZITADEL_CONFIGURED_EVENT, type ZitadelProject } from "../config.js";
import type { ZitadelClientSession } from "../middleware.js";
import { loadingStore, onPage, type ZitadelStoreFailure } from "./store.js";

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
 * It reads the project and proxy path that `configureZitadel()` set up, and it shows the answer of
 * the page's session, which lives in `@zitadel/components/session`: it reads when something
 * subscribes and there is no answer yet, and keeps the answer for the rest of the page's life. A
 * sign-out by `signOut()` or by a widget changes it at once, and so does a read a widget starts,
 * because they all use one session per project. It reads again on `refresh()`, when another tab of
 * the site signs in or out, when the Back button restores the page, and once `configureZitadel()`
 * supplies the project it lacked. If the only read so far failed, the next subscriber tries once
 * more, without setting `isRefreshing`.
 *
 * The session itself lives in `@zitadel/components/session`, which also listens to the other tabs.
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
 * Where a session store reads its project and hears the page's events.
 *
 * The page's store reads `configureZitadel()` and listens on `document`. A test builds a store of its
 * own with its own configuration and an `EventTarget` of its own, so no two stores share an answer.
 *
 * @internal
 */
export interface ZitadelSessionStoreSource {
  /**
   * Returns the project to read the session of, or `null` when none is known yet.
   *
   * @returns The project, or `null`.
   */
  readonly config: () => ZitadelProject | null;
  /**
   * Where the session change and configuration events arrive. The page's store passes `document`.
   */
  readonly events: EventTarget;
}

/**
 * Builds the snapshot of a failed session read. A failed read keeps the last answer and reports the
 * failure.
 *
 * @param previous - The snapshot the store holds.
 * @param failure - Why the read gave no answer.
 * @returns The snapshot to publish.
 */
function failedSession(
  previous: ZitadelSessionSnapshot,
  failure: ZitadelStoreFailure,
): ZitadelSessionSnapshot {
  const error: ZitadelSessionError =
    failure.reason === "no_project"
      ? {
          code: "session.no_project",
          message: "No project id is known: call configureZitadel() before reading the session.",
        }
      : {
          code: "session.read_failed",
          message: failure.error instanceof Error ? failure.error.message : String(failure.error),
        };
  if (previous.status === "authenticated" || previous.status === "unauthenticated") {
    return { ...previous, error, isRefreshing: false };
  }
  return { status: "error", session: null, error, isRefreshing: false };
}

/**
 * Shapes a session snapshot before it is published.
 *
 * A read that finds the same user as the last one keeps the last `session` object, so a framework
 * that compares by reference sees no change and re-renders nothing that depends only on it. The
 * identity and the error are frozen too, so no subscriber can change what every other one reads.
 *
 * @param previous - The snapshot the store holds.
 * @param next - The snapshot about to be published.
 * @returns The snapshot to publish.
 */
function publishedSession(
  previous: ZitadelSessionSnapshot,
  next: ZitadelSessionSnapshot,
): ZitadelSessionSnapshot {
  const before = previous.session;
  const after = next.session;
  const unchanged =
    before !== null &&
    after !== null &&
    before.userId === after.userId &&
    before.identifier === after.identifier &&
    before.identifierProperty === after.identifierProperty &&
    before.display === after.display;
  const session = unchanged ? before : after ? Object.freeze({ ...after }) : null;
  return {
    ...next,
    session,
    error: next.error ? Object.freeze({ ...next.error }) : null,
  };
}

/**
 * What the page session's state is to an app: the client-safe identity, and a failure as plain data.
 *
 * @param previous - The snapshot the store holds.
 * @param state - The store's state.
 * @returns The snapshot to publish.
 */
function snapshotOf(
  previous: ZitadelSessionSnapshot,
  state: SessionSnapshot,
): ZitadelSessionSnapshot {
  if (state.status === "loading") {
    return loading;
  }
  const user = state.data?.user ?? null;
  const isRefreshing = state.refreshing;
  let answer: ZitadelSessionSnapshot;
  if (user?.user_id) {
    answer = {
      status: "authenticated",
      session: {
        userId: user.user_id,
        identifier: user.user?.identifier ?? null,
        identifierProperty: user.user?.identifier_property ?? null,
        display: user.user?.display ?? null,
      },
      error: null,
      isRefreshing,
    };
  } else {
    answer = {
      status: state.data === undefined ? "error" : "unauthenticated",
      session: null,
      error: null,
      isRefreshing,
    };
  }
  let next: ZitadelSessionSnapshot;
  if (state.status !== "failed") {
    next = answer;
  } else {
    next = {
      ...failedSession(answer, {
        reason: "read_failed",
        error: state.error,
      }),
      isRefreshing,
    };
  }
  return Object.freeze(publishedSession(previous, next));
}

/**
 * One subscriber of a session store, and the last snapshot it was given.
 */
interface Subscriber {
  /**
   * Called with each new snapshot.
   */
  readonly listener: (snapshot: ZitadelSessionSnapshot) => void;
  /**
   * The last snapshot it was given.
   */
  told: ZitadelSessionSnapshot;
}

/**
 * A {@link SessionStore} as an app sees it: the client-safe identity, and a failure as plain data. It
 * reads nothing itself. It only translates the store's state into a snapshot and back out.
 */
class SessionView implements ZitadelSessionStore {
  private readonly source: ZitadelSessionStoreSource;

  private readonly first = new Set<Subscriber>();

  private readonly listeners = new Set<Subscriber>();

  private readonly endings = new Set<() => void>();

  private session: Session | null = null;

  private shown: {
    readonly state: SessionSnapshot | null;
    readonly snapshot: ZitadelSessionSnapshot;
  } = {
    state: null,
    snapshot: loading,
  };

  /**
   * @param source - Where the view reads its project and hears the page's events.
   */
  constructor(source: ZitadelSessionStoreSource) {
    this.source = source;
    source.events.addEventListener(ZITADEL_CONFIGURED_EVENT, () => {
      if (!this.session && this.shown.snapshot.error?.code === "session.no_project") {
        void this.refresh();
      }
    });
  }

  /**
   * Returns the current snapshot, the same object until the store's state changes.
   *
   * @returns The current snapshot.
   */
  readonly getSnapshot = (): ZitadelSessionSnapshot => {
    const state = this.session?.get() ?? null;
    if (state !== null && state !== this.shown.state) {
      this.shown = {
        state,
        snapshot: snapshotOf(this.shown.snapshot, state),
      };
    }
    return this.shown.snapshot;
  };

  /**
   * Returns the snapshot to render on a server and to hydrate from.
   *
   * @returns The `loading` snapshot.
   */
  readonly getServerSnapshot = (): ZitadelSessionSnapshot => {
    return loading;
  };

  /**
   * Calls the listener at once with the current snapshot, then after each change.
   *
   * @param listener - Called with the snapshot.
   * @returns The function that stops listening.
   */
  readonly subscribe = (listener: (snapshot: ZitadelSessionSnapshot) => void): (() => void) => {
    return this.add(this.listeners, listener);
  };

  /**
   * Subscribes like {@link subscribe}, but the listener is told of each change before any listener of
   * {@link subscribe}.
   *
   * @param listener - Called with the snapshot.
   * @returns The function that stops listening.
   */
  readonly subscribeFirst = (
    listener: (snapshot: ZitadelSessionSnapshot) => void,
  ): (() => void) => {
    return this.add(this.first, listener);
  };

  /**
   * Listens for the end of the session of the project this view reads, also before that project is
   * known.
   *
   * @param listener - Called once for each ended session.
   * @returns The function that stops listening.
   */
  readonly onEnded = (listener: () => void): (() => void) => {
    this.endings.add(listener);
    return () => {
      this.endings.delete(listener);
    };
  };

  /**
   * Reads the session again.
   *
   * @returns The snapshot of the newest read. It never rejects.
   */
  readonly refresh = async (): Promise<ZitadelSessionSnapshot> => {
    await this.connect()?.refresh();
    return this.getSnapshot();
  };

  /**
   * Waits for an answer, reading one if needed.
   *
   * @returns The newest snapshot. It never rejects.
   */
  readonly settled = async (): Promise<ZitadelSessionSnapshot> => {
    await this.connect()?.settled();
    return this.getSnapshot();
  };

  /**
   * Returns the store of the configured project, subscribing to it the first time. Without a project
   * it shows `session.no_project` and returns `null`.
   *
   * @returns The store, or `null` while no project is known.
   */
  connect(): Session | null {
    if (this.session) {
      return this.session;
    }
    const project = this.source.config();
    if (!project?.projectId) {
      const { snapshot } = this.shown;
      if (!awaitsProject(snapshot)) {
        this.shown = {
          state: null,
          snapshot: Object.freeze(failedSession(snapshot, { reason: "no_project" })),
        };
        this.tell(this.shown.snapshot);
      }
      return null;
    }
    let store: Session;
    if (this.source.events === document) {
      store = Session.of(project);
    } else {
      store = new Session(project, this.source.events);
    }
    this.session = store;
    store.subscribe(() => {
      this.tell(this.getSnapshot());
    });
    // An older copy of the components package can own the page's session, without `onEnded`.
    const shared: Partial<Pick<Session, "onEnded">> = store;
    if (typeof shared.onEnded === "function") {
      store.onEnded(() => {
        for (const listener of [...this.endings]) {
          if (this.endings.has(listener)) {
            listener();
          }
        }
      });
    }
    return store;
  }

  /**
   * Gives every listener the snapshot it was not given yet. Each listener keeps the last snapshot it
   * was given, so a read of {@link getSnapshot} by anyone else cannot swallow a change.
   *
   * @param snapshot - The newest snapshot.
   */
  private tell(snapshot: ZitadelSessionSnapshot): void {
    for (const subscribers of [this.first, this.listeners]) {
      for (const entry of [...subscribers]) {
        if (entry.told !== snapshot && subscribers.has(entry)) {
          entry.told = snapshot;
          notify(entry.listener, snapshot);
        }
      }
    }
  }

  /**
   * Adds a subscriber, gives it the current snapshot and reads the session if there is no answer yet.
   *
   * @param subscribers - The set the subscriber joins.
   * @param listener - Called with the snapshot.
   * @returns The function that stops listening.
   */
  private add(
    subscribers: Set<Subscriber>,
    listener: (snapshot: ZitadelSessionSnapshot) => void,
  ): () => void {
    const store = this.connect();
    const snapshot = this.getSnapshot();
    const entry = {
      listener,
      told: snapshot,
    };
    subscribers.add(entry);
    notify(listener, snapshot);
    void store?.settled();
    return () => {
      subscribers.delete(entry);
    };
  }
}

/**
 * Subscribes to a store so that the listener is told of each change before any other subscriber.
 *
 * A framework can remove a component as soon as its subscriber hears a change, as Solid does, and
 * the component takes its callbacks with it. A store of another make subscribes as usual.
 *
 * @param store - The store to subscribe to.
 * @param listener - Called with the snapshot.
 * @returns The function that stops listening.
 *
 * @internal
 */
export function subscribeFirst(
  store: ZitadelSessionStore,
  listener: (snapshot: ZitadelSessionSnapshot) => void,
): () => void {
  if (store instanceof SessionView) {
    return store.subscribeFirst(listener);
  }
  return store.subscribe(listener);
}

/**
 * Listens for the end of the session a store shows, such as a `signOut({ redirectTo })` that leaves
 * the page and keeps the store showing the user until it is gone. A store of another make reports
 * nothing.
 *
 * @param store - The store whose session to watch.
 * @param listener - Called once for each ended session.
 * @returns The function that stops listening.
 *
 * @internal
 */
export function onSessionEnded(store: ZitadelSessionStore, listener: () => void): () => void {
  if (store instanceof SessionView) {
    return store.onEnded(listener);
  }
  return () => {};
}

/**
 * Calls one subscriber. A subscriber that throws does not stop the others.
 *
 * @param listener - The subscriber.
 * @param snapshot - The snapshot to give it.
 */
function notify(
  listener: (snapshot: ZitadelSessionSnapshot) => void,
  snapshot: ZitadelSessionSnapshot,
): void {
  try {
    listener(snapshot);
  } catch (error) {
    console.error("[zitadel] a store subscriber threw:", error);
  }
}

/**
 * Builds a session store: the page session of the source's project, shaped for an app. It holds no
 * answer of its own, so a sign-out by `signOut()` or by a widget shows here at once. The page has
 * one store, which {@link sessionStore} returns; a test builds its own, with an event target of its
 * own, so it starts with no answer whatever other tests did.
 *
 * @param source - Where the store reads its project and hears the page's events.
 * @returns A browser session store.
 *
 * @internal
 *
 * @example
 * ```ts
 * import { createSessionStore } from "@zitadel/sdk-core/session";
 *
 * const store = createSessionStore({
 *   config: () => ({ projectId: "my-project", proxyPath: "/__nextgen" }),
 *   events: new EventTarget(),
 * });
 * ```
 */
export function createSessionStore(source: ZitadelSessionStoreSource): ZitadelSessionStore {
  return new SessionView(source);
}

/**
 * The store that a server gets: it reads nothing, keeps no state and renders `loading`.
 */
const serverStore: ZitadelSessionStore = loadingStore(loading);

/**
 * The page's one browser store, built the first time a browser asks for it.
 */
const page: { store?: ZitadelSessionStore } = {};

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
  if (!onPage()) {
    return serverStore;
  }
  page.store ??= createSessionStore({ config: getZitadelConfig, events: document });
  return page.store;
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

/**
 * The user views made so far, one per session snapshot, so the same session snapshot always gives the
 * same user snapshot.
 */
const userViews = new WeakMap<ZitadelSessionSnapshot, ZitadelUserSnapshot>();

/**
 * Whether a snapshot says no more than that no project is configured yet.
 *
 * It is a misconfiguration once the application has started, and only a wait before: an app
 * initializer can still call `configureZitadel()`, after which the store reads by itself.
 *
 * @param snapshot - The snapshot of a bound resource, such as a session or a user snapshot.
 * @returns `true` for the `session.no_project` answer.
 *
 * @internal
 */
export function awaitsProject(snapshot: object): boolean {
  if (!("error" in snapshot)) {
    return false;
  }
  const { error } = snapshot;
  return (
    typeof error === "object" &&
    error !== null &&
    "code" in error &&
    error.code === "session.no_project"
  );
}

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
 * Which of the two session components a session snapshot shows: `ZitadelSignedIn` for `signed-in`,
 * `ZitadelSignedOut` for `signed-out` and neither for `null`.
 *
 * Every UI SDK's components ask this one function, so no SDK compares the status itself. Only an
 * answer shows anything: `loading`, a first read that failed and a status the server adds later are
 * all `null`. A failed refresh keeps the last answer, so it keeps the same gate.
 *
 * @param snapshot - The session snapshot, or anything that carries its `status`.
 * @returns `signed-in`, `signed-out`, or `null` when there is no answer.
 *
 * @internal
 *
 * @example
 * ```ts
 * import { sessionGate, sessionStore } from "@zitadel/sdk-core/session";
 *
 * const shown = sessionGate(sessionStore().getSnapshot()) === "signed-in";
 * ```
 */
export function sessionGate(
  snapshot: Pick<ZitadelSessionSnapshot, "status">,
): "signed-in" | "signed-out" | null {
  if (snapshot.status === "authenticated") {
    return "signed-in";
  }
  if (snapshot.status === "unauthenticated") {
    return "signed-out";
  }
  return null;
}
