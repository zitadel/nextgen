import { getClient, type ZitadelProject, ZITADEL_SESSION_CHANGED_EVENT } from "@zitadel/api/config";
import { AuthUnauthorizedError, SessNotFoundError } from "@zitadel/api/generated/errors";

import { SessionBroadcast } from "./broadcast.js";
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
   * Resolves with the answer the page has, reading only if it has none. It never rejects.
   *
   * @returns The state once no read is running.
   */
  settled(): Promise<PageSessionState>;
  /**
   * Revokes the session. Afterwards the state is signed out, unless there was nothing to revoke and
   * a read that started later has already answered. A revoked session is announced to the other
   * tabs.
   *
   * @param init - Passed to both requests, for example an abort signal.
   * @returns `true` once this call revoked a session, `false` when there was none to revoke.
   * @throws When the server could not be asked or refused the revoke. The state does not change.
   */
  signOut(init?: RequestInit): Promise<boolean>;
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

  function read(): void {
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
          const known = state.status !== "loading" && state.status !== "error";
          publish(
            known
              ? { ...state, error, isRefreshing: false }
              : { status: "error", session: null, error, isRefreshing: false },
          );
        },
      );
    running = current;
    if (state.status !== "loading") {
      publish({ ...state, isRefreshing: true });
    }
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
      if (state.status === "loading" && !running) {
        read();
      }
      return newest();
    },
    async signOut(init) {
      clock += 1;
      const asked = clock;
      const ended = await revokeSession(getClient(project), project, init);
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
        return true;
      }
      if (answered > asked) {
        return false;
      }
      if (newestRead < asked) {
        newestRead = clock;
        drop();
      }
      signedOutAt = clock;
      publish({ ...signedOutState, isRefreshing: running !== undefined });
      return false;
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
