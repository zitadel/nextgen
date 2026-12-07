import type { ReactiveController, ReactiveControllerHost } from "lit";

import { getSession, revokeSession } from "../orchestrator/api-client.js";
import type { resolveApi } from "../orchestrator/resolve-api.js";
import { emit } from "../internal/emit.js";
import { SESSION_CHANGED_EVENT, SessionBroadcast } from "./broadcast.js";
import { describeSessionFailure, isNoSession, type SessionPhase } from "./errors.js";

/**
 * The project and API handle a host resolves to.
 */
export type ResolvedApi = ReturnType<typeof resolveApi>;

/**
 * Who is signed in, as the session read named them.
 */
export interface SignedInVisitor {
  /**
   * The human-readable name, empty when the session has none.
   */
  readonly display: string;
  /**
   * The identifier the visitor signed in with, empty when the session has none.
   */
  readonly identifier: string;
  /**
   * The visitor's user ID.
   */
  readonly userId: string;
}

/**
 * Why the element shows an error: a failed step, or an app-supplied URL it refused to follow.
 */
export interface SessionFailure {
  /**
   * The step that failed, or `navigation` for a refused URL.
   */
  readonly phase: SessionPhase | "navigation";
  /**
   * The text the element shows.
   */
  readonly message: string;
}

/**
 * Everything a {@link SessionController} knows, replaced as one value whenever it changes.
 */
interface SessionSnapshot {
  /**
   * Who the last read named, or `null` while nobody is shown.
   */
  readonly visitor: SignedInVisitor | null;
  /**
   * Whether a sign-out is in flight.
   */
  readonly signingOut: boolean;
  /**
   * The error to show, or `null` while there is none.
   */
  readonly failure: SessionFailure | null;
}

/**
 * The detail of a `zitadel-signout` event, before the listeners' `waitUntil` is added.
 */
export interface SessionSignoutDetail {
  /**
   * The human-readable name of the visitor who signed out, empty when the session had none.
   */
  readonly display: string;
  /**
   * The identifier the visitor signed in with, empty when the session had none.
   */
  readonly identifier: string;
}

/**
 * What a {@link SessionController} needs from its host.
 */
export interface SessionControllerOptions {
  /**
   * The element the controller belongs to. It re-renders on every change and receives the events.
   */
  readonly host: ReactiveControllerHost & HTMLElement;
  /**
   * Returns the host's project and API handle, and throws while no project is resolvable.
   */
  readonly resolve: () => ResolvedApi;
  /**
   * Runs after a read of the session settles, whatever it found.
   */
  readonly onSettled?: () => void;
  /**
   * Announces a sign-out to the other tabs. Defaults to the page's own broadcast, and `null`
   * announces nothing.
   */
  readonly broadcast?: Pick<SessionBroadcast, "announce"> | null;
}

/**
 * The signed-in visitor and the sign-out call shared by `<zitadel-session>` and
 * `<zitadel-logout>`.
 *
 * @remarks
 * It reads `GET /sessions/me` once a project is resolvable, again whenever another tab changes the
 * session, and again when its host is attached again. `DELETE /sessions/me` ends the session. A
 * read that a newer read or a sign-out replaces drops its answer.
 *
 * @fires {CustomEvent<SessionSignoutDetail>} zitadel-signout - The session was revoked; carries the display and identifier.
 * @fires {CustomEvent<SessionErrorDetail>} zitadel-session-error - Loading the session or signing out failed with something other than the backend's no-session answer.
 */
export class SessionController implements ReactiveController {
  /**
   * The element the controller belongs to.
   */
  private readonly host: ReactiveControllerHost & HTMLElement;

  /**
   * Returns the host's project and API handle, and throws while no project is resolvable.
   */
  private readonly resolve: () => ResolvedApi;

  /**
   * Runs after a read of the session settles.
   */
  private readonly onSettled: (() => void) | undefined;

  /**
   * Where a sign-out is announced to the other tabs, or `null` where there is none.
   */
  private readonly broadcast: Pick<SessionBroadcast, "announce"> | null;

  /**
   * What the controller knows now. It is replaced, never changed, so a render sees one consistent
   * state.
   */
  private snapshot: SessionSnapshot = { visitor: null, signingOut: false, failure: null };

  /**
   * Ends the listener for other tabs' changes while the host is attached; `null` while detached.
   */
  private connection: AbortController | null = null;

  /**
   * The read that may still answer. Aborting it makes its answer dropped; `null` before the first
   * read of an attachment.
   */
  private reading: AbortController | null = null;

  /**
   * Attaches the controller to its host.
   *
   * @param options - The host and what it resolves, runs and announces.
   */
  constructor(options: SessionControllerOptions) {
    this.host = options.host;
    this.resolve = options.resolve;
    this.onSettled = options.onSettled;
    this.broadcast =
      options.broadcast === undefined ? SessionBroadcast.shared() : options.broadcast;
    this.host.addController(this);
  }

  /**
   * The visitor's human-readable name, empty while nobody is shown.
   *
   * @returns The name the session read gave.
   */
  get display(): string {
    return this.snapshot.visitor?.display ?? "";
  }

  /**
   * The identifier the visitor signed in with, empty while nobody is shown.
   *
   * @returns The identifier the session read gave.
   */
  get identifier(): string {
    return this.snapshot.visitor?.identifier ?? "";
  }

  /**
   * The visitor's user ID, empty while nobody is shown. A host that renders only for a signed-in
   * visitor checks it.
   *
   * @returns The user ID the session read gave.
   */
  get userId(): string {
    return this.snapshot.visitor?.userId ?? "";
  }

  /**
   * The single identity line: the name, else the identifier, else the user ID.
   *
   * @returns The line to show for the visitor.
   */
  get label(): string {
    return this.display || this.identifier || this.userId;
  }

  /**
   * Whether a sign-out is in flight.
   *
   * @returns `true` from the start of {@link SessionController.signOut} until the server answers.
   */
  get loading(): boolean {
    return this.snapshot.signingOut;
  }

  /**
   * The text of the error to show, empty when there is none.
   *
   * @returns The message of the current failure.
   */
  get errorMessage(): string {
    return this.snapshot.failure?.message ?? "";
  }

  /**
   * Reads the session, and starts listening for changes other tabs announce.
   */
  hostConnected(): void {
    const connection = new AbortController();
    this.connection = connection;
    document.addEventListener(
      SESSION_CHANGED_EVENT,
      () => {
        void this.read();
      },
      { signal: connection.signal },
    );
    void this.read();
  }

  /**
   * Stops listening and drops a read in flight, so a host that is attached again reads afresh.
   */
  hostDisconnected(): void {
    this.connection?.abort();
    this.connection = null;
    this.reading?.abort();
    this.reading = null;
  }

  /**
   * Reads the session once a framework has assigned the project after the host mounted.
   */
  hostUpdated(): void {
    if (this.connection !== null && this.reading === null) {
      void this.read();
    }
  }

  /**
   * Hides the current error.
   */
  clearError(): void {
    this.replace({ failure: null });
  }

  /**
   * Forgets the visitor the last read named, so a host that renders only for a signed-in visitor
   * stops rendering once the session is revoked.
   */
  clearIdentity(): void {
    this.replace({ visitor: null });
  }

  /**
   * Shows the error of an app-supplied URL the host refused to follow.
   *
   * @param message - The text to show.
   */
  refuseNavigation(message: string): void {
    this.replace({ failure: { phase: "navigation", message } });
  }

  /**
   * Revokes the session in the host's project, with credentials; the server clears the cookie.
   *
   * @remarks
   * The revoke is sent whatever the last read found, since the cookie may have changed since: a
   * session that is already gone, or one of another project that the server refuses to revoke,
   * leaves nobody signed in here, so sign-out completes and the other project's session stays.
   * Once the server has answered, `onRevoked` runs, the other tabs are told, and
   * `zitadel-signout` fires.
   *
   * @param onRevoked - Runs once the session is revoked, before the event fires.
   * @returns `true` once revoked; `false` when it failed, after showing the error.
   */
  async signOut(onRevoked?: () => void): Promise<boolean> {
    this.replace({ signingOut: true, failure: null });
    try {
      const { client, project } = this.resolve();
      await revokeSession(client, project.projectId);
    } catch (error) {
      const detail = describeSessionFailure(error, "signout");
      this.replace({ signingOut: false, failure: { phase: "signout", message: detail.message } });
      void emit(this.host, "zitadel-session-error", detail);
      return false;
    }
    this.reading?.abort();
    this.replace({ signingOut: false });
    onRevoked?.();
    this.broadcast?.announce("signed-out");
    const detail: SessionSignoutDetail = { display: this.display, identifier: this.identifier };
    await emit(this.host, "zitadel-signout", detail, { waitForListeners: true });
    return true;
  }

  /**
   * Replaces the snapshot with itself changed by `change`, and asks the host to render.
   *
   * @param change - The parts of the snapshot that differ.
   */
  private replace(change: Partial<SessionSnapshot>): void {
    this.snapshot = { ...this.snapshot, ...change };
    this.host.requestUpdate();
  }

  /**
   * Reads the session and shows who it names, or nobody. A failed read keeps the visitor shown and
   * shows the error; a read that succeeds drops an earlier read's error but keeps a sign-out's.
   * Does nothing while no project is resolvable.
   *
   * @returns Once the read has settled.
   */
  private async read(): Promise<void> {
    let resolved: ResolvedApi;
    try {
      resolved = this.resolve();
    } catch {
      return;
    }
    this.reading?.abort();
    const reading = new AbortController();
    this.reading = reading;
    try {
      const outcome = await getSession(resolved.client, resolved.project.projectId).then(
        (session) => ({ session }),
        (error: unknown) => (isNoSession(error) ? { session: null } : { error }),
      );
      if (reading.signal.aborted) {
        return;
      }
      if ("error" in outcome) {
        const detail = describeSessionFailure(outcome.error, "load");
        this.replace({ failure: { phase: "load", message: detail.message } });
        void emit(this.host, "zitadel-session-error", detail);
        return;
      }
      this.replace({
        visitor:
          outcome.session === null
            ? null
            : {
                display: outcome.session.user?.display ?? "",
                identifier: outcome.session.user?.identifier ?? "",
                userId: outcome.session.user_id ?? "",
              },
        failure: this.snapshot.failure?.phase === "load" ? null : this.snapshot.failure,
      });
    } finally {
      this.onSettled?.();
    }
  }
}
