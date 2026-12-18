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
import { REREAD, Store } from "../../store/index.js";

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
  readonly detail?: { readonly display: string; readonly identifier: string } | undefined;
  /**
   * Fires `zitadel-signout` also when there was no session to end, as the sign-out buttons do.
   */
  readonly always?: boolean | undefined;
};

/**
 * One sign-out call's place among the calls that share a single revoke.
 */
class Revoke {
  /**
   * @param owner - Whether this call started the revoke the others joined.
   * @param revoked - Whether the server ended a session.
   */
  constructor(owner: boolean, revoked: boolean) {
    this.owner = owner;
    this.revoked = revoked;
  }

  private readonly owner: boolean;

  private readonly revoked: boolean;

  /**
   * Whether this call, and not one it joined, ended the session.
   */
  get ended(): boolean {
    return this.revoked && this.owner;
  }

  /**
   * Whether this call started the revoke.
   */
  get started(): boolean {
    return this.owner;
  }
}

/**
 * What a finished sign-out sets in motion.
 */
class SignOutOutcome {
  /**
   * @param revoke - This call's place among the shared revoke.
   * @param asked - What the page showed when the call began.
   * @param always - Whether the event fires also when nothing ended.
   */
  constructor(revoke: Revoke, asked: SessionSnapshot, always: boolean) {
    this.revoke = revoke;
    this.asked = asked;
    this.always = always;
  }

  private readonly revoke: Revoke;

  private readonly asked: SessionSnapshot;

  private readonly always: boolean;

  /**
   * Whether `zitadel-signout` fires.
   */
  get firesEvent(): boolean {
    return this.revoke.ended || (this.always && this.revoke.started);
  }

  /**
   * Whether the other tabs hear of it: the call ended a session, or found it gone while the page
   * still showed a user, which happens when an earlier revoke lost its response.
   */
  get tellsOtherTabs(): boolean {
    return this.revoke.ended || (this.revoke.started && Boolean(this.asked.data?.user));
  }
}

/**
 * Where a sign-out lands: the element that hears the event and the page it goes to.
 */
class Landing {
  /**
   * Where `zitadel-signout` fires.
   */
  readonly host: EventTarget;

  /**
   * The http or https page to go to, or `undefined` to stay.
   */
  readonly destination: string | undefined;

  /**
   * Read after the revoke answered, because an element can leave the page while it runs. One that
   * left fires on `document` and does not navigate.
   *
   * @param options - What the call asked for.
   */
  constructor(options: SignOutOptions) {
    const { target } = options;
    const removed = target !== undefined && target instanceof Node && !target.isConnected;
    const wanted = options.redirectTo || undefined;
    this.host = target === undefined || removed ? document : target;
    this.destination = removed || (wanted && !Session.allows(wanted)) ? undefined : wanted;
  }

  /**
   * Whether going there ends the page the user is on.
   */
  get leavesPage(): boolean {
    return this.destination !== undefined && leavesDocument(this.destination);
  }

  /**
   * Goes there, if there is a place to go.
   */
  go(): void {
    if (this.destination) {
      window.location.href = this.destination;
    }
  }
}

/**
 * What the other tabs can be told about the session.
 */
type SessionChange = "signed-in" | "signed-out";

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

  private readonly store: Store<SessionData, SessionChange>;

  private revoking: Promise<boolean> | null = null;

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
    this.store = new Store<SessionData, SessionChange>({
      fetch: async () => {
        try {
          const session = await getSession(this.client, project);
          if (session === null) {
            return Object.freeze({ user: null, otherProject: true });
          }
          return session.user_id ? Object.freeze({ user: session, otherProject: false }) : NOBODY;
        } catch (error) {
          if (error instanceof AuthUnauthorizedError || error instanceof SessNotFoundError) {
            return NOBODY;
          }
          throw error;
        }
      },
      plugins: [
        Store.broadcast<SessionChange>({
          listen: (listener) => {
            events.addEventListener(ZITADEL_SESSION_CHANGED_EVENT, listener);
            return () => {
              events.removeEventListener(ZITADEL_SESSION_CHANGED_EVENT, listener);
            };
          },
          send: (message) => {
            SessionBroadcast.shared()?.announce(message);
          },
        }),
      ],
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
  signIn(exchange: () => Promise<void> = () => Promise.resolve()): Promise<void> {
    return this.store.mutate(
      async () => {
        await exchange();
        this.store.reset();
      },
      { messages: ["signed-in"] },
    );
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
    const asked = this.get();
    const owner = this.revoking === null;
    this.revoking ??= revokeSession(this.client, this.project).finally(() => {
      this.revoking = null;
    });
    const revoke = new Revoke(owner, await this.revoking);
    const landing = new Landing(options);
    const outcome = new SignOutOutcome(revoke, asked, options.always === true);
    await this.store.mutate(
      async () => {
        if (outcome.firesEvent) {
          const detail = options.detail ?? { display: "", identifier: "" };
          void emit(landing.host, "zitadel-signout", detail);
        }
      },
      {
        messages: outcome.tellsOtherTabs ? ["signed-out"] : [],
        result: () => {
          if (this.get() !== asked) {
            return REREAD;
          }
          if (!revoke.ended && asked.data?.otherProject) {
            return asked.data;
          }
          return landing.leavesPage ? (this.get().data ?? REREAD) : NOBODY;
        },
      },
    );
    landing.go();
    return revoke.ended;
  }
}
