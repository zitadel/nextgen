import { getClient, type ZitadelProject, ZITADEL_SESSION_CHANGED_EVENT } from "@zitadel/api/config";
import { AuthUnauthorizedError, SessNotFoundError } from "@zitadel/api/generated/errors";

import { SessionBroadcast } from "./broadcast.js";
import { emit } from "../internal/emit.js";

export { isHttpUrl } from "../internal/sign-out-target.js";
import { getSession, revokeSession, type SessionIdentity } from "../orchestrator/api-client.js";

/**
 * The project a session belongs to. `platform` marks the platform's own session.
 */
export type PageSessionProject = ZitadelProject & { readonly platform?: boolean };

/**
 * What the page knows about one project's session.
 */
export interface PageSessionState {
  /**
   * `loading` until the first answer. `error` while no read has ever answered. `other-project` means
   * the cookie holds a live session of another project, which is nobody to show here.
   */
  readonly status: "loading" | "authenticated" | "unauthenticated" | "other-project" | "error";
  /**
   * The session, or `null` unless `authenticated`.
   */
  readonly session: SessionIdentity | null;
  /**
   * What the latest read failed with, or `null`. A failed read keeps the last answer.
   */
  readonly error: unknown;
  /**
   * Whether a read is running over an earlier answer.
   */
  readonly isRefreshing: boolean;
}

/**
 * The state before any answer has arrived.
 */
export const loadingPageSession: PageSessionState = Object.freeze({
  status: "loading",
  session: null,
  error: null,
  isRefreshing: false,
});

/**
 * The options of {@link PageSession.signOut}. All of them are optional.
 */
export interface PageSessionSignOutOptions {
  /**
   * Where to go once the user is signed out and the event's listeners are done. The caller decides
   * that the URL is safe to open. When unset or empty, the page stays where it is.
   */
  readonly redirectTo?: string | undefined;
  /**
   * Where `zitadel-signout` fires. An element that has left the page by then is replaced by
   * `document`. Defaults to `document`.
   */
  readonly target?: EventTarget | undefined;
  /**
   * The detail of `zitadel-signout`, next to `waitUntil`.
   */
  readonly detail?: { readonly display: string; readonly identifier: string } | undefined;
  /**
   * Fires `zitadel-signout` also when there was no session to end, as the sign-out buttons do.
   */
  readonly always?: boolean | undefined;
  /**
   * Passed to both requests, for example an abort signal.
   */
  readonly init?: RequestInit | undefined;
}

/**
 * One project's session on the page: the answer, the read that fetches it and the sign-out that
 * ends it. The widgets, the SDKs' session store and `signOut()` all use the same one, so none of
 * them has to tell the others what happened.
 */
export interface PageSession {
  /**
   * Returns what the page knows now. The same object is returned until it changes.
   *
   * @returns The current state.
   */
  getState(): PageSessionState;
  /**
   * Calls `listener` after each change.
   *
   * @param listener - Called with the new state.
   * @returns The function that stops listening.
   */
  subscribe(listener: (state: PageSessionState) => void): () => void;
  /**
   * Reads the session again and resolves once no read is running. It never rejects.
   *
   * @returns The state after the newest read.
   */
  refresh(): Promise<PageSessionState>;
  /**
   * Resolves with the answer the page has. It reads only if there is none, or if the only read so
   * far failed. Such a read is quiet: it never sets `isRefreshing`, and a retry that fails again
   * publishes nothing, so a component that mounts can call it without causing a render loop. It
   * never rejects.
   *
   * @returns The state once no read is running.
   */
  settled(): Promise<PageSessionState>;
  /**
   * Reads the session again, quietly, unless a read is already running: `isRefreshing` stays as it
   * is, so only an answer that arrives is seen. For a widget that has just mounted. It never rejects.
   *
   * @returns The state once no read is running.
   */
  revalidate(): Promise<PageSessionState>;
  /**
   * Drops the answer and reads the session of whoever just signed in. Until that read answers the
   * state is `loading`, so the previous user is not shown to the new one. It never rejects.
   *
   * @returns The state after the newest read.
   */
  signedIn(): Promise<PageSessionState>;
  /**
   * Signs out, all of it: revokes the session, fires `zitadel-signout` and waits for the work its
   * listeners ask for, shows the user as signed out, tells the other tabs and then navigates to
   * `redirectTo`. In that order, because showing signed out removes components that need the event,
   * and a route guard reacting to it must not win over `redirectTo`.
   *
   * Calls made while a revoke is in flight share it. A call made while an earlier one still waits
   * for listeners resolves once its revoke has answered, and leaves the navigation to that call. A
   * failed revoke changes nothing and rejects.
   *
   * @param options - Where to fire the event and where to go afterwards.
   * @returns `true` when a session was revoked, `false` when there was none to revoke.
   * @throws When the session could not be revoked.
   */
  signOut(options?: PageSessionSignOutOptions): Promise<boolean>;
}

/**
 * The state of a project nobody is signed in to.
 */
const signedOutState: PageSessionState = Object.freeze({
  status: "unauthenticated",
  session: null,
  error: null,
  isRefreshing: false,
});

/**
 * Reads one answer from the server.
 *
 * @param project - The project whose session to read.
 * @returns The state the server's answer amounts to.
 * @throws When the server gave no answer about the session.
 */
async function readState(project: PageSessionProject): Promise<PageSessionState> {
  let session: SessionIdentity | null;
  try {
    session = await getSession(getClient(project), project);
  } catch (error) {
    if (error instanceof AuthUnauthorizedError || error instanceof SessNotFoundError) {
      return signedOutState;
    }
    throw error;
  }
  if (session === null) {
    return Object.freeze({ ...signedOutState, status: "other-project" });
  }
  if (!session.user_id) {
    return signedOutState;
  }
  return Object.freeze({ status: "authenticated", session, error: null, isRefreshing: false });
}

/**
 * Builds the session of one project. A page uses {@link pageSession}; a test builds its own, with an
 * event target of its own.
 *
 * Answers are ordered by one counter. Every read and every sign-out takes the next number when it
 * starts, so "which is newer" is a comparison of two numbers:
 *
 * - a read publishes only while it is the newest read;
 * - a sign-out that revoked a session outranks every read that started before it answered. If one
 *   of them started after it asked, the user may have signed in meanwhile, so it reads again;
 * - a sign-out that found no session outranks every read, except one that started after it asked
 *   and has already answered;
 * - a failed read says nothing about the session, so it never replaces a sign-out's answer.
 *
 * @param project - The project whose session this is.
 * @param events - Where `zitadel-session-changed` arrives.
 * @returns The project's session.
 */
export function createPageSession(project: PageSessionProject, events: EventTarget): PageSession {
  const listeners = new Set<(state: PageSessionState) => void>();
  let state = loadingPageSession;
  let clock = 0;
  let newestRead = 0;
  let answered = 0;
  let signedOutAt = 0;
  let running: Promise<void> | undefined;
  let wake = (): void => {};
  let replaced = new Promise<void>((resolve) => {
    wake = resolve;
  });

  function drop(): void {
    const waiting = wake;
    replaced = new Promise<void>((resolve) => {
      wake = resolve;
    });
    running = undefined;
    waiting();
  }

  function publish(next: PageSessionState): void {
    if (
      next.status === state.status &&
      next.session === state.session &&
      next.error === state.error &&
      next.isRefreshing === state.isRefreshing
    ) {
      return;
    }
    state = Object.freeze(next);
    for (const listener of [...listeners]) {
      try {
        listener(state);
      } catch (error) {
        console.error("[zitadel] a session subscriber threw:", error);
      }
    }
  }

  function read(quiet = false): void {
    drop();
    clock += 1;
    const ticket = clock;
    newestRead = ticket;
    const current: Promise<void> = Promise.resolve()
      .then(() => readState(project))
      .then(
        (next) => {
          if (ticket !== newestRead) {
            return;
          }
          answered = ticket;
          running = undefined;
          publish(next);
        },
        (error: unknown) => {
          if (ticket !== newestRead) {
            return;
          }
          running = undefined;
          if (ticket < signedOutAt) {
            publish({ ...state, isRefreshing: false });
            return;
          }
          if (quiet && state.status === "error") {
            return;
          }
          const known = state.status !== "loading" && state.status !== "error";
          publish(
            known
              ? { ...state, error, isRefreshing: false }
              : { status: "error", session: null, error, isRefreshing: false },
          );
        },
      );
    running = current;
    if (!quiet && state.status !== "loading") {
      publish({ ...state, isRefreshing: true });
    }
  }

  /**
   * Drops the answer, which was somebody else's or nobody, and reads again.
   */
  function readSignedInSession(): void {
    drop();
    publish(loadingPageSession);
    read();
  }

  /**
   * Shows the user as signed out and tells the other tabs, unless a read that started after a
   * revoke which found no session has already answered.
   *
   * @param asked - When the revoke started, on the store's clock.
   * @param ended - Whether a session was revoked.
   */
  function publishSignOut(asked: number, ended: boolean): void {
    clock += 1;
    if (ended) {
      const overlapped = newestRead > asked;
      newestRead = clock;
      drop();
      signedOutAt = clock;
      publish(signedOutState);
      SessionBroadcast.shared()?.announce("signed-out");
      if (overlapped) {
        read();
      }
      return;
    }
    if (answered > asked) {
      return;
    }
    if (newestRead < asked) {
      newestRead = clock;
      drop();
    }
    signedOutAt = clock;
    publish({ ...signedOutState, isRefreshing: running !== undefined });
  }

  /**
   * One revoke and what hangs off it: the server's answer, the work of the event's listeners, and
   * the moment the page shows the user as signed out.
   */
  type Revoke = {
    answered: Promise<boolean>;
    listeners: Promise<void>[];
    shown: Promise<void>;
  };
  /**
   * The revoke waiting for the server, which calls made meanwhile share.
   */
  let revoking: Revoke | undefined;
  /**
   * The call that will navigate, where it will go and what it waits for first.
   */
  let leaving: { redirectTo: string | undefined; waitFor: Promise<unknown>[] } | undefined;

  /**
   * Fires `zitadel-signout` from the caller's element, or from `document` if it has none on the page.
   *
   * @param options - The sign-out the event belongs to.
   * @returns Once the listeners' work is done, or has taken too long.
   */
  function fire(options: PageSessionSignOutOptions): Promise<void> {
    const { target } = options;
    const host = !target || (target instanceof Node && !target.isConnected) ? document : target;
    return emit(host, "zitadel-signout", options.detail ?? { display: "", identifier: "" }, {
      waitForListeners: true,
    });
  }

  /**
   * Starts a revoke, or joins the one waiting for the server. The page shows signed out only after
   * the event has fired and its listeners are done.
   *
   * @param options - The sign-out asking for the revoke.
   * @returns The revoke.
   */
  function revoke(options: PageSessionSignOutOptions): Revoke {
    if (revoking) {
      const shared = revoking;
      if (options.always) {
        void shared.answered.then(
          () => {
            shared.listeners.push(fire(options));
          },
          () => {},
        );
      }
      return shared;
    }
    clock += 1;
    const asked = clock;
    const answered = revokeSession(getClient(project), project, options.init);
    const listeners: Promise<void>[] = [];
    const shown = answered.then(async (ended) => {
      if (ended || options.always) {
        listeners.push(fire(options));
      }
      try {
        for (const listener of listeners) {
          await listener;
        }
      } finally {
        publishSignOut(asked, ended);
      }
    });
    const run: Revoke = { answered, listeners, shown };
    revoking = run;
    const clear = (): void => {
      revoking = undefined;
    };
    answered.then(clear, clear);
    shown.catch(() => {});
    return run;
  }

  async function newest(): Promise<PageSessionState> {
    while (running) {
      await Promise.race([running, replaced]);
    }
    return state;
  }

  events.addEventListener(ZITADEL_SESSION_CHANGED_EVENT, () => {
    if (clock > 0) {
      read();
    }
  });

  return {
    getState: () => state,
    subscribe(listener) {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    refresh() {
      read();
      return newest();
    },
    settled() {
      if ((state.status === "loading" || state.status === "error") && !running) {
        read(true);
      }
      return newest();
    },
    revalidate() {
      if (!running) {
        read(true);
      }
      return newest();
    },
    signedIn() {
      readSignedInSession();
      return newest();
    },
    async signOut(options = {}) {
      const run = revoke(options);
      if (leaving) {
        const first = leaving;
        first.waitFor.push(Promise.allSettled([run.shown]));
        const ended = await run.answered;
        first.redirectTo = options.redirectTo || first.redirectTo;
        return ended;
      }
      const first = { redirectTo: options.redirectTo, waitFor: [run.shown] as Promise<unknown>[] };
      leaving = first;
      let ended: boolean;
      try {
        ended = await run.answered;
        for (const work of first.waitFor) {
          await work;
        }
      } finally {
        leaving = undefined;
      }
      if (first.redirectTo) {
        window.location.href = first.redirectTo;
      }
      return ended;
    },
  };
}

/**
 * Where the page keeps its sessions, one per project. Every copy of this module in a page, such as
 * the one in the standalone components and the one in an app's bundle, resolves the same key.
 */
const SLOT = Symbol.for("@zitadel/components/page-sessions");

/**
 * Returns the page's session of `project`, creating it on first use. Two calls for the same project,
 * reached the same way, return the same one.
 *
 * @param project - The project whose session to return.
 * @returns The page's session of that project.
 */
export function pageSession(project: PageSessionProject): PageSession {
  const slots = globalThis as Record<symbol, Map<string, PageSession> | undefined>;
  slots[SLOT] ??= new Map<string, PageSession>();
  const sessions = slots[SLOT];
  const key = JSON.stringify([
    project.projectId,
    (project.proxyPath ?? "").replace(/\/+$/, ""),
    project.platform === true,
  ]);
  let session = sessions.get(key);
  if (!session) {
    SessionBroadcast.shared();
    session = createPageSession(project, document);
    sessions.set(key, session);
  }
  return session;
}
