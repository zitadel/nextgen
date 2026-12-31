import { getClient, type ZitadelProject, ZITADEL_SESSION_CHANGED_EVENT } from "@zitadel/api/config";
import { AuthUnauthorizedError, SessNotFoundError } from "@zitadel/api/generated/errors";
import type { ZitadelClient } from "@zitadel/api/runtime/client";

import { emit } from "../../../internal/emit.js";
import { leavesDocument } from "../../../internal/leaves-document.js";
import { isHttpUrl } from "../../../internal/sign-out-target.js";
import {
  getSession,
  revokeSession,
  type SessionIdentity,
} from "../../../orchestrator/api-client.js";
import { SessionBroadcast } from "../../../session/broadcast.js";
import { refreshOn, Store } from "../../store/index.js";

/**
 * Who the session cookie belongs to, as far as one project is concerned. `user` is `null` when
 * nobody is signed in, and also when the cookie belongs to another project (`otherProject`).
 */
export type SessionData = {
  readonly user: SessionIdentity | null;
  readonly otherProject: boolean;
};

/**
 * What the page knows about a session right now.
 */
export type SessionSnapshot = ReturnType<Session["get"]>;

/**
 * The project a session belongs to. `platform` marks the platform's own session.
 */
export type SessionProject = ZitadelProject & { readonly platform?: boolean };

/**
 * The options of {@link Session.signOut}. All of them are optional.
 */
export type SignOutOptions = {
  /**
   * Where to go afterwards. When unset or empty, the page stays where it is.
   */
  readonly redirectTo?: string | undefined;
  /**
   * Where `zitadel-signout` fires. Defaults to `document`, which also replaces an element that has
   * left the page.
   */
  readonly target?: EventTarget | undefined;
  /**
   * The detail of `zitadel-signout`.
   */
  readonly detail?:
    | {
        readonly display: string;
        readonly identifier: string;
      }
    | undefined;
  /**
   * Fires `zitadel-signout` also when there was no session to end, as the sign-out buttons do.
   */
  readonly always?: boolean | undefined;
};

/**
 * The data of a project nobody is signed in to.
 */
const NOBODY: SessionData = Object.freeze({
  user: null,
  otherProject: false,
});

/**
 * Where the page keeps its sessions, one per project, shared by every copy of this module.
 */
const SLOT = Symbol.for("@zitadel/components/sessions");

/**
 * Everything about the signed-in session of one project. The business logic is here. Holding the
 * data is left to a generic {@link Store}.
 */
export class Session {
  private readonly client: ZitadelClient;

  private readonly project: SessionProject;

  private readonly store: Store<SessionData>;

  private revoking: Promise<boolean> | null = null;

  /**
   * Whether `zitadel-signout` is being dispatched. A listener that calls `signOut()` again meanwhile
   * gets `false` at once, so it neither fires the event again nor sends another request.
   */
  private firing = false;

  /**
   * The data of the user a sign-out already ended while the page kept showing them, so a later call
   * for the same shown user does not fire the event or tell the other tabs again.
   */
  private keptEnded: SessionData | undefined;

  /**
   * The {@link onEnded} listeners.
   */
  private readonly endings = new Set<() => void>();

  /**
   * A page uses {@link Session.of}. A test builds its own.
   *
   * @param project - The project whose session this is.
   * @param events - Where `zitadel-session-changed` arrives.
   * @param timeoutMs - How long one request may take before it fails.
   */
  constructor(project: SessionProject, events: EventTarget, timeoutMs = 10_000) {
    this.project = project;
    this.client = getClient(project).with({ timeoutMs });
    this.store = new Store<SessionData>(async () => {
      try {
        const session = await getSession(this.client, project);
        if (session === null) {
          return Object.freeze({
            user: null,
            otherProject: true,
          });
        }
        if (!session.user_id) {
          return NOBODY;
        }
        const held = this.store.snapshot.value?.data;
        const same =
          held?.user?.user_id === session.user_id &&
          held.user.user?.display === session.user?.display &&
          held.user.user?.identifier === session.user?.identifier &&
          held.user.user?.identifier_property === session.user?.identifier_property;
        if (held?.user && same) {
          return held;
        }
        return Object.freeze({
          user: session,
          otherProject: false,
        });
      } catch (error) {
        if (error instanceof AuthUnauthorizedError || error instanceof SessNotFoundError) {
          return NOBODY;
        }
        throw error;
      }
    });
    refreshOn(this.store, (signal) => {
      events.addEventListener(ZITADEL_SESSION_CHANGED_EVENT, signal);
      return () => {
        events.removeEventListener(ZITADEL_SESSION_CHANGED_EVENT, signal);
      };
    });
  }

  /**
   * Returns the page's session of `project`, creating it on first use.
   *
   * @param project - The project whose session to return.
   * @returns The same session for the same project, reached the same way.
   */
  static of(project: SessionProject): Session {
    const slots = globalThis as Record<symbol, Map<string, Session> | undefined>;
    const sessions = slots[SLOT] ?? new Map<string, Session>();
    slots[SLOT] = sessions;
    const key = JSON.stringify([
      project.projectId,
      (project.proxyPath ?? "").replace(/\/+$/, ""),
      project.platform === true,
      project.publishableKey ?? "",
      project.url ?? "",
    ]);
    const known = sessions.get(key);
    if (known) {
      return known;
    }
    SessionBroadcast.shared();
    const session = new Session(project, document);
    sessions.set(key, session);
    return session;
  }

  /**
   * Whether a redirect target is safe to navigate to.
   *
   * @param url - The target.
   * @returns `true` for an http or https target, which rules out `javascript:` and `data:`.
   */
  static allows(url: string): boolean {
    return isHttpUrl(url);
  }

  /**
   * @returns What the page knows now, the same object until it changes.
   */
  get() {
    const snapshot = this.store.snapshot.value;
    if (snapshot === undefined) {
      throw new Error("A session store always holds a snapshot.");
    }
    return snapshot;
  }

  /**
   * @param listener - Called after each change.
   * @returns The function that stops listening.
   */
  subscribe(listener: () => void): () => void {
    return this.store.snapshot.listen(listener);
  }

  /**
   * Calls the listener each time a sign-out of this project's session ends the session of the user the
   * page shows, or finds it already ended, once the store shows the result. When the page then leaves, the
   * store keeps showing the user, and the listener still runs. It does not run when another user signed in
   * meanwhile. A listener that throws does not stop the others.
   *
   * @param listener - Called once for each ended session.
   * @returns The function that stops listening.
   */
  onEnded(listener: () => void): () => void {
    this.endings.add(listener);
    return () => {
      this.endings.delete(listener);
    };
  }

  /**
   * Reads the session again and shows that it does. It never rejects.
   */
  refresh(): Promise<void> {
    return this.store.refresh();
  }

  /**
   * Checks the answer again without showing that it does. A component calls this when it mounts.
   */
  revalidate(): Promise<void> {
    return this.store.load();
  }

  /**
   * Waits for an answer, reading one only if there is none. It never rejects.
   */
  settled(): Promise<void> {
    return this.store.settled();
  }

  /**
   * Signs in: forgets the previous user, tells the other tabs and reads the new user.
   *
   * @param exchange - Turns the finished login into the session cookie, if that is still to do.
   */
  async signIn(exchange: () => Promise<void> = () => Promise.resolve()): Promise<void> {
    await exchange();
    this.store.reset();
    SessionBroadcast.shared()?.announce("signed-in");
    void this.store.refresh();
  }

  /**
   * Signs out: ends the session, fires `zitadel-signout`, tells the other tabs, and then either goes
   * to `redirectTo` or shows the user as signed out. A page that is about to be left keeps showing
   * what it showed. Nothing waits for the listeners of the event.
   *
   * Calls made at the same time share one request and fire one event, and only the first of them
   * ended the session. If what the page shows changed while the request ran, for example through a
   * sign-in, the answer is read again instead of assumed.
   * The other tabs are told when this call ended the session, and also when it found the session
   * gone while the page still showed a user: an earlier revoke can succeed and lose its response.
   * A `target` that was removed from the page while the request ran does not navigate, and neither
   * does a `redirectTo` that is not an http or https target.
   *
   * @param options - Where to fire the event and where to go afterwards.
   * @returns `true` when this call ended a session.
   * @throws When the session could not be ended. Nothing changes then.
   */
  async signOut(options: SignOutOptions = {}): Promise<boolean> {
    if (this.firing) {
      if (options.redirectTo && Session.allows(options.redirectTo)) {
        window.location.href = options.redirectTo;
      }
      return false;
    }
    const asked = this.get();
    const first = this.revoking === null;
    this.revoking ??= revokeSession(this.client, this.project).finally(() => {
      this.revoking = null;
    });
    const ended = (await this.revoking) && first;
    const { target } = options;
    const removed = target !== undefined && target instanceof Node && !target.isConnected;
    const wanted = options.redirectTo || undefined;
    let redirectTo: string | undefined = wanted;
    if (removed || (wanted && !Session.allows(wanted))) {
      redirectTo = undefined;
    }
    let host: EventTarget = document;
    if (target !== undefined && !removed) {
      host = target;
    }
    const foundGone = first && asked.data?.user && this.keptEnded !== asked.data;
    if (ended || (options.always && first) || foundGone) {
      const shown = asked.data?.user?.user;
      const detail = options.detail ?? {
        display: shown?.display ?? "",
        identifier: shown?.identifier ?? "",
      };
      this.firing = true;
      void emit(host, "zitadel-signout", detail);
      this.firing = false;
    }
    if (ended || foundGone) {
      SessionBroadcast.shared()?.announce("signed-out");
    }
    const keepsShown =
      (!ended && asked.data?.otherProject === true) ||
      (redirectTo !== undefined && leavesDocument(redirectTo));
    const current = this.get();
    const answerChanged =
      current.data?.user?.user_id !== asked.data?.user?.user_id ||
      current.data?.otherProject !== asked.data?.otherProject;
    if (answerChanged) {
      void this.store.refresh();
    } else if (keepsShown && asked.data) {
      this.keptEnded = asked.data;
      this.store.show(asked.data);
    } else if (keepsShown) {
      void this.store.refresh();
    } else {
      this.store.show(NOBODY);
    }
    if ((ended || foundGone) && !answerChanged) {
      this.firing = true;
      for (const listener of [...this.endings]) {
        if (!this.endings.has(listener)) {
          continue;
        }
        try {
          listener();
        } catch (error) {
          console.error("[zitadel] a sign-out listener threw:", error);
        }
      }
      this.firing = false;
    }
    if (redirectTo) {
      window.location.href = redirectTo;
    }
    return ended;
  }
}
