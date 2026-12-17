import { ZITADEL_SESSION_CHANGED_EVENT } from "@zitadel/api/config";

import { SessionBroadcast } from "./broadcast.js";
import { LatestTask } from "./latest-task.js";
import { ObservableValue } from "./observable-value.js";
import { SessionApi, type SessionProject } from "./session-api.js";
import { SessionState, SessionStatus } from "./session-state.js";
import { type SignOutOptions, SignOutRound } from "./sign-out.js";
import { leavesDocument } from "../internal/leaves-document.js";

export { isHttpUrl } from "../internal/sign-out-target.js";
export type { SessionProject } from "./session-api.js";
export { SessionState, SessionStatus } from "./session-state.js";
export type { SignOutOptions } from "./sign-out.js";

/**
 * Where the page keeps its stores, one per project. Every copy of this module in a page, such as the
 * one in the standalone components and the one in an app's bundle, resolves the same key.
 */
const SLOT = Symbol.for("@zitadel/components/session-stores");

/**
 * One project's session on the page.
 *
 * Components and SDKs render {@link SessionStore.getState} and call the methods. All reading,
 * ordering, signing out and telling other tabs happens here.
 */
export class SessionStore {
  private readonly state = new ObservableValue(SessionState.loading, SessionState.equal);

  private readonly reads = new LatestTask();

  private readonly api: SessionApi;

  private round: SignOutRound | null = null;

  /**
   * A page uses {@link SessionStore.of}. A test builds its own.
   *
   * @param project - The project whose session this is.
   * @param events - Where `zitadel-session-changed` arrives.
   * @param timeoutMs - How long one request may take before it fails.
   */
  constructor(project: SessionProject, events: EventTarget, timeoutMs = 10_000) {
    this.api = new SessionApi(project, timeoutMs);
    events.addEventListener(ZITADEL_SESSION_CHANGED_EVENT, () => {
      if (this.reads.marker !== null) {
        void this.refresh();
      }
    });
  }

  /**
   * Returns the page's store of `project`, creating it on first use.
   *
   * @param project - The project whose store to return.
   * @returns The same store for the same project, reached the same way.
   */
  static of(project: SessionProject): SessionStore {
    const slots = globalThis as Record<symbol, Map<string, SessionStore> | undefined>;
    const stores = slots[SLOT] ?? new Map<string, SessionStore>();
    slots[SLOT] = stores;
    const key = JSON.stringify([
      project.projectId,
      (project.proxyPath ?? "").replace(/\/+$/, ""),
      project.platform === true,
    ]);
    const known = stores.get(key);
    if (known) {
      return known;
    }
    SessionBroadcast.shared();
    const store = new SessionStore(project, document);
    stores.set(key, store);
    return store;
  }

  /**
   * Returns what the page knows now.
   *
   * @returns The current state, the same object until it changes.
   */
  getState(): SessionState {
    return this.state.value;
  }

  /**
   * Calls `listener` after each change.
   *
   * @param listener - Called with the new state.
   * @returns The function that stops listening.
   */
  subscribe(listener: (state: SessionState) => void): () => void {
    return this.state.subscribe(listener);
  }

  /**
   * Reads the session from the server. Of overlapping reads, only the newest is shown.
   *
   * @param options - A `quiet` read does not set `isRefreshing`, and a quiet retry of a failed read
   *   that fails again changes nothing, so a component can ask on mount without a render loop.
   * @returns The state once no read is running. It never rejects.
   */
  async refresh(options: { readonly quiet?: boolean } = {}): Promise<SessionState> {
    const idle = this.reads.start(async (isLatest) => {
      try {
        const answer = await this.api.read();
        if (isLatest()) {
          this.state.set(answer);
        }
      } catch (error) {
        const state = this.state.value;
        const failedAgain =
          options.quiet === true && state.status === SessionStatus.Error && !state.isRefreshing;
        if (isLatest() && !failedAgain) {
          this.state.set(state.failed(error));
        }
      }
    });
    if (!options.quiet) {
      this.state.set(this.state.value.refreshing());
    }
    await idle;
    return this.state.value;
  }

  /**
   * Returns the answer the page already has, and reads only if there is none.
   *
   * @returns The state once no read is running. It never rejects.
   */
  async settled(): Promise<SessionState> {
    const { status } = this.state.value;
    const unanswered = status === SessionStatus.Loading || status === SessionStatus.Error;
    if (unanswered && !this.reads.running) {
      return this.refresh({ quiet: true });
    }
    await this.reads.idle();
    return this.state.value;
  }

  /**
   * Checks the answer again without showing that it does. A component calls this when it mounts.
   *
   * @returns The state once no read is running. It never rejects.
   */
  async revalidate(): Promise<SessionState> {
    if (!this.reads.running) {
      return this.refresh({ quiet: true });
    }
    await this.reads.idle();
    return this.state.value;
  }

  /**
   * Tells the store that somebody just signed in. It tells the other tabs, forgets the previous user
   * and reads the new one.
   *
   * @returns The state of whoever signed in. It never rejects.
   */
  signedIn(): Promise<SessionState> {
    SessionBroadcast.shared()?.announce("signed-in");
    this.state.set(SessionState.loading);
    return this.refresh();
  }

  /**
   * Signs out: ends the session, fires `zitadel-signout`, waits for its listeners, shows the user as
   * signed out, tells the other tabs and navigates.
   *
   * @param options - Where to fire the event and where to go afterwards.
   * @returns `true` when this call ended a session.
   * @throws When the session could not be ended. Nothing changes then.
   */
  async signOut(options: SignOutOptions = {}): Promise<boolean> {
    if (this.round) {
      return (await this.round.join(options)).ended;
    }
    const round = new SignOutRound(() => this.api.revoke());
    this.round = round;
    const readBefore = this.reads.marker;
    const call = round.join(options);
    const outcome = await round.outcome();
    this.round = null;
    if (outcome) {
      const leaving = outcome.redirectTo !== "" && leavesDocument(outcome.redirectTo);
      const readSince = this.reads.marker !== readBefore;
      if (!leaving && (outcome.ended || !readSince)) {
        this.reads.cancel();
        this.state.set(SessionState.signedOut);
      }
      if (outcome.ended) {
        SessionBroadcast.shared()?.announce("signed-out");
      }
      if (!leaving && readSince) {
        void this.refresh({ quiet: true });
      }
      if (outcome.redirectTo) {
        window.location.href = outcome.redirectTo;
      }
    }
    return (await call).ended;
  }
}
