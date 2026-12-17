import { getClient, type ZitadelProject, ZITADEL_SESSION_CHANGED_EVENT } from "@zitadel/api/config";
import type { ZitadelClient } from "@zitadel/api/runtime/client";
import { AuthUnauthorizedError, SessNotFoundError } from "@zitadel/api/generated/errors";

import { SessionBroadcast } from "./broadcast.js";
import { emit } from "../internal/emit.js";
import { leavesDocument } from "../internal/leaves-document.js";
import { once } from "../internal/once.js";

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
}

/**
 * The options of {@link createPageSession}.
 */
export interface PageSessionSettings {
  /**
   * How long one request of the session may take before it fails.
   *
   * @defaultValue 10 seconds.
   */
  readonly timeoutMs?: number;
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
   * Reads the session again without setting `isRefreshing`, unless a read is already running. For a
   * component that has just mounted: what is on screen changes only if the answer did. It never
   * rejects.
   *
   * @returns The state once no read is running.
   */
  revalidate(): Promise<PageSessionState>;
  /**
   * Call once a sign-in has been exchanged for the session cookie. It tells the other tabs, drops
   * the answer and reads the session of whoever signed in, so the previous user is not shown to the
   * new one. It never rejects.
   *
   * @returns The state after the newest read.
   */
  signedIn(): Promise<PageSessionState>;
  /**
   * Signs out, all of it: revokes the session, fires `zitadel-signout` and waits for the work its
   * listeners ask for, tells the other tabs, shows the user as signed out and navigates to
   * `redirectTo`. A page that is about to be left keeps showing what it showed.
   *
   * Sign-outs that overlap finish together: the page changes and navigates once, after the last
   * event has fired, to the last `redirectTo` of a call that succeeded. A failed revoke changes
   * nothing and rejects.
   *
   * @param options - Where to fire the event and where to go afterwards.
   * @returns `true` when this call revoked a session.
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
 * @param client - The client to read with.
 * @param project - The project whose session to read.
 * @returns The state the server's answer amounts to.
 * @throws When the server gave no answer about the session.
 */
async function readState(
  client: ZitadelClient,
  project: PageSessionProject,
): Promise<PageSessionState> {
  let session: SessionIdentity | null;
  try {
    session = await getSession(client, project);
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
 * Every read, and every sign-out the page shows, takes the next number of one counter, and a read
 * publishes only while its number is the newest. That is the whole ordering rule.
 *
 * @param project - The project whose session this is.
 * @param events - Where `zitadel-session-changed` arrives.
 * @param settings - How long a request may take.
 * @returns The project's session.
 */
export function createPageSession(
  project: PageSessionProject,
  events: EventTarget,
  { timeoutMs = 10_000 }: PageSessionSettings = {},
): PageSession {
  const client = getClient(project).with({ timeoutMs });
  const listeners = new Set<(state: PageSessionState) => void>();
  let state = loadingPageSession;
  let version = 0;
  let reading = false;
  const waiting: ((state: PageSessionState) => void)[] = [];

  /**
   * Makes `next` the state and tells the subscribers, unless nothing changed.
   *
   * @param next - The new state.
   */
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

  /**
   * Publishes the newest answer and releases everybody waiting for one.
   *
   * @param next - The answer.
   */
  function answer(next: PageSessionState): void {
    reading = false;
    publish(next);
    for (const resolve of waiting.splice(0)) {
      resolve(state);
    }
  }

  /**
   * Resolves with the state once no read is running.
   *
   * @returns The newest state.
   */
  function newest(): Promise<PageSessionState> {
    if (!reading) {
      return Promise.resolve(state);
    }
    return new Promise((resolve) => {
      waiting.push(resolve);
    });
  }

  /**
   * Reads the session. A read that a newer one has overtaken publishes nothing.
   *
   * @param quiet - Leaves `isRefreshing` alone, and says nothing when a failed read fails again.
   * @returns The state once no read is running.
   */
  function read(quiet = false): Promise<PageSessionState> {
    version += 1;
    const mine = version;
    reading = true;
    if (!quiet && state.status !== "loading") {
      publish({ ...state, isRefreshing: true });
    }
    void Promise.resolve()
      .then(() => readState(client, project))
      .then(
        (next) => {
          if (mine === version) {
            answer(next);
          }
        },
        (error: unknown) => {
          if (mine !== version) {
            return;
          }
          if (quiet && state.status === "error") {
            answer(state);
            return;
          }
          const known = state.status !== "loading" && state.status !== "error";
          answer(
            known
              ? { ...state, error, isRefreshing: false }
              : { status: "error", session: null, error, isRefreshing: false },
          );
        },
      );
    return newest();
  }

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

  const revoke = once(() => revokeSession(client, project));
  let lastRevoke: Promise<boolean> | undefined;

  /**
   * How many sign-outs have not finished firing their event.
   */
  let active = 0;

  /**
   * What the sign-outs that overlap add up to. `asked` is the counter when the first one started, and
   * `finished` settles once the last one is done.
   */
  let batch = newBatch();

  /**
   * Starts counting a new batch of sign-outs.
   *
   * @returns The empty batch.
   */
  function newBatch() {
    let done = (): void => {};
    const finished = new Promise<void>((resolve) => {
      done = resolve;
    });
    return {
      asked: version,
      ended: false,
      succeeded: false,
      redirectTo: "",
      finished,
      done,
    };
  }

  /**
   * Ends a batch of sign-outs: tells the other tabs, shows the user as signed out and navigates. If a
   * read started meanwhile, somebody may have signed in again, so the server is asked once more.
   */
  function finish(): void {
    const { asked, ended, succeeded, redirectTo } = batch;
    if (!succeeded) {
      return;
    }
    const leaving = redirectTo !== "" && leavesDocument(redirectTo);
    const raced = version !== asked;
    if (!leaving && (ended || !raced)) {
      version += 1;
      answer(signedOutState);
    }
    if (ended) {
      SessionBroadcast.shared()?.announce("signed-out");
    }
    if (raced && !leaving) {
      void read(true);
    }
    if (redirectTo) {
      window.location.href = redirectTo;
    }
  }

  events.addEventListener(ZITADEL_SESSION_CHANGED_EVENT, () => {
    if (version > 0) {
      void read();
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
    refresh: () => read(),
    settled() {
      if (!reading && (state.status === "loading" || state.status === "error")) {
        return read(true);
      }
      return newest();
    },
    revalidate: () => (reading ? newest() : read(true)),
    signedIn() {
      SessionBroadcast.shared()?.announce("signed-in");
      publish(loadingPageSession);
      return read();
    },
    async signOut(options = {}) {
      const opened = active === 0;
      if (opened) {
        batch = newBatch();
      }
      const mine = batch;
      active += 1;
      let ended: boolean;
      try {
        const run = revoke();
        const first = run !== lastRevoke;
        lastRevoke = run;
        ended = (await run) && first;
        batch.succeeded = true;
        batch.ended ||= ended;
        batch.redirectTo = options.redirectTo || batch.redirectTo;
        if (ended || options.always) {
          await fire(options);
        }
      } finally {
        active -= 1;
        if (active === 0) {
          finish();
          mine.done();
        }
      }
      if (opened) {
        await mine.finished;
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
