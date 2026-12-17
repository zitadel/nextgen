import type { ReactiveController, ReactiveControllerHost } from "lit";

import {
  ZITADEL_SESSION_CHANGED_EVENT,
  ZITADEL_SESSION_STALE_EVENT,
  type ZitadelSessionStaleDetail,
} from "@zitadel/api/config";
import { AuthUnauthorizedError, SessNotFoundError } from "@zitadel/api/generated/errors";
import { ApiError, apiErrorCode } from "@zitadel/api/runtime/fetch";

import { getSession, revokeSession, type SessionIdentity } from "./api-client.js";
import type { resolveApi } from "./resolve-api.js";
import { emit } from "../internal/emit.js";
import { SessionBroadcast } from "../session/broadcast.js";

type Resolved = ReturnType<typeof resolveApi>;

/**
 * The backend itself answered that the request carries no live session: a `401` with its
 * `auth.unauthorized` code or a `404` with `sess.not_found`. A gateway's 401 or 404 without the
 * backend's code says nothing about the session, so it is an error like a 5xx.
 *
 * @param error - The rejection of a session request.
 * @returns Whether the rejection is the backend's no-session answer.
 */
function isNoSession(error: unknown): boolean {
  return error instanceof AuthUnauthorizedError || error instanceof SessNotFoundError;
}

/**
 * The fixed message each failed phase shows. The request's own text (its method, URL and project)
 * stays out of the UI and the event, so a server error reads the same whatever the request was.
 */
const FAILURE_MESSAGE = {
  load: "Could not load the session. Please try again.",
  signout: "Sign-out failed. Please try again.",
} as const;

type SessionPhase = keyof typeof FAILURE_MESSAGE;

/**
 * Describes a failed session request for the `zitadel-session-error` event. The `message` is the
 * text the widget shows; `status` and `code` are set when the server answered with an error.
 *
 * @param error - What the request rejected with.
 * @param phase - Whether the identity load or the sign-out failed.
 * @returns The detail: `{ status?, code?, message, phase }`.
 */
function sessionErrorDetail(
  error: unknown,
  phase: SessionPhase,
): { status?: number; code?: string; message: string; phase: SessionPhase } {
  const message = FAILURE_MESSAGE[phase];
  if (error instanceof ApiError) {
    return { status: error.status, code: apiErrorCode(error), message, phase };
  }
  return { message, phase };
}

/**
 * The signed-in identity and the sign-out call shared by `<zitadel-session>`
 * and `<zitadel-logout>`: `GET /projects/{project_id}/sessions/me` once a project
 * is resolvable, again on re-attach and on `zitadel-session-changed`, and
 * `DELETE /projects/{project_id}/sessions/me` that fires `zitadel-signout` on
 * success.
 *
 * @fires {CustomEvent<ZitadelSignoutDetail>} zitadel-signout - The session was revoked; carries the display and identifier.
 * @fires {CustomEvent<ZitadelSessionErrorDetail>} zitadel-session-error - Loading the session or signing out failed with something other than the backend's no-session answer.
 */
export class SessionController implements ReactiveController {
  display = "";

  identifier = "";

  userId = "";

  /**
   * `true` once the last read found no session for this host, so there is no one to show.
   */
  signedOut = false;

  loading = false;

  errorMessage = "";

  /**
   * The read of who is signed in for this attachment of the host. A stopped read drops its answer,
   * and no other starts until it is reset. A read waits until a project resolves, at connect time
   * or once a framework assigns `project` after mounting.
   */
  private currentRead?: AbortController;

  /**
   * When the newest read started, as a `performance.now()` timestamp.
   */
  private readStartedAt = Number.NEGATIVE_INFINITY;

  /**
   * Where the newest read stands.
   */
  private readState: "running" | "answered" | "failed" = "answered";

  /**
   * Whether `signOut()` found no session while the newest read ran, so its failure means signed out.
   */
  private signedOutIfReadFails = false;

  /**
   * Drops the error shown and reads the identity again once another tab has changed the session.
   *
   * @returns Nothing; the read runs in the background.
   */
  private readonly onSessionChanged = (): void => {
    this.errorMessage = "";
    this.currentRead?.abort();
    this.currentRead = undefined;
    this.startRead();
  };

  /**
   * Shows nobody once `signOut()` found no session of the host's project. Nothing is read for it: a
   * read can fail, and a `zitadel-session-error` listener that calls `signOut()` would loop.
   *
   * A read that started after `signOut()` asked knows more, because the user can sign in while
   * `signOut()` waits for the server: its answer stands, and only its failure means signed out.
   *
   * @param event - The stale event.
   */
  private readonly onNoSession = (event: Event): void => {
    const { detail } = event as CustomEvent<ZitadelSessionStaleDetail>;
    if (detail.projectId !== this.projectId()) {
      return;
    }
    if (this.readStartedAt > detail.askedAt && this.readState !== "failed") {
      this.signedOutIfReadFails = this.readState === "running";
      return;
    }
    this.currentRead?.abort();
    this.errorMessage = "";
    this.show(null, true);
  };

  /**
   * Reads the identity again once something else on the page has signed the user out. The host's
   * own sign-out is handled by {@link SessionController.signOut}.
   *
   * @param event - The `zitadel-signout` event.
   */
  private readonly onSignedOut = (event: Event): void => {
    if (!event.composedPath().includes(this.host)) {
      this.onSessionChanged();
    }
  };

  /**
   * The element the controller reads the session for.
   */
  private readonly host: ReactiveControllerHost & HTMLElement;

  /**
   * Returns the host's project and API handle, throwing while no project is resolvable.
   */
  private readonly resolve: () => Resolved;

  /**
   * Runs once a read shows a different identity than the one shown.
   */
  private readonly onIdentityChanged?: () => void;

  /**
   * Attaches the controller to its host.
   *
   * @param host - The element the controller reads the session for.
   * @param resolve - Returns the host's project and API handle, throwing while no
   *   project is resolvable.
   * @param onIdentityChanged - Runs once a read shows a different identity than
   *   the one shown.
   */
  constructor(
    host: ReactiveControllerHost & HTMLElement,
    resolve: () => Resolved,
    onIdentityChanged?: () => void,
  ) {
    this.host = host;
    this.resolve = resolve;
    this.onIdentityChanged = onIdentityChanged;
    host.addController(this);
  }

  /**
   * Reads the identity and starts hearing other tabs' session changes.
   */
  hostConnected(): void {
    this.startRead();
    document.addEventListener(ZITADEL_SESSION_CHANGED_EVENT, this.onSessionChanged);
    document.addEventListener(ZITADEL_SESSION_STALE_EVENT, this.onNoSession);
    document.addEventListener("zitadel-signout", this.onSignedOut);
  }

  /**
   * Stops hearing other tabs and drops the answer of a read still running. Attaching it again reads
   * afresh.
   */
  hostDisconnected(): void {
    this.currentRead?.abort();
    this.currentRead = undefined;
    document.removeEventListener(ZITADEL_SESSION_CHANGED_EVENT, this.onSessionChanged);
    document.removeEventListener(ZITADEL_SESSION_STALE_EVENT, this.onNoSession);
    document.removeEventListener("zitadel-signout", this.onSignedOut);
  }

  /**
   * Starts the read once a project resolves after the host first rendered.
   */
  hostUpdated(): void {
    this.startRead();
  }

  /** Single identity line: human-readable name, then identifier, then user id. */
  get label(): string {
    return this.display || this.identifier || this.userId;
  }

  clearError(): void {
    this.errorMessage = "";
    this.host.requestUpdate();
  }

  /**
   * Forgets the identity the last read named, so a host that renders only for
   * a signed-in visitor stops rendering once the session is revoked.
   */
  clearIdentity(): void {
    this.display = "";
    this.identifier = "";
    this.userId = "";
    this.host.requestUpdate();
  }

  /**
   * Revokes the session in the host's project with credentials; the server
   * clears the cookie. Fires `zitadel-signout` (after `onRevoked`) and resolves
   * `true` on success; on failure sets `errorMessage` and resolves `false`.
   * It also resolves `false` when the host was removed from the page before the
   * revoke answered, so the caller does not navigate a page the host has left.
   * The revoke is sent whatever the identity read found, since the cookie may
   * have changed since: a session that is already gone, or one of another
   * project that the server refuses to revoke, leaves nobody signed in here, so
   * sign-out completes and the other project's session stays. Other tabs are
   * told only when this call revoked a session. Once revoked, a
   * read still running is stopped, so its answer cannot show the user again.
   *
   * @param onRevoked - Called once the revoke call has resolved, before
   *   `zitadel-signout` fires; `<zitadel-logout>` uses it to close its menu.
   * @returns `true` when the host is still attached after the sign-out, including when there was
   *   no session left to revoke; `false` when the revoke failed or the host was removed first.
   */
  async signOut(onRevoked?: () => void): Promise<boolean> {
    this.loading = true;
    this.errorMessage = "";
    this.host.requestUpdate();
    // Another tab's change can clear the identity while the revoke runs.
    const signedOut = { display: this.display, identifier: this.identifier };

    let ended: boolean;
    try {
      const { client, project } = this.resolve();
      ended = await revokeSession(client, project);
    } catch (error) {
      const detail = sessionErrorDetail(error, "signout");
      this.errorMessage = detail.message;
      this.loading = false;
      this.host.requestUpdate();
      void emit(this.host, "zitadel-session-error", detail);
      return false;
    }

    // Stopped, not reset: no other read starts, and an earlier answer cannot show the user again.
    this.currentRead?.abort();
    const attached = this.host.isConnected;
    onRevoked?.();
    if (ended) {
      SessionBroadcast.shared()?.announce("signed-out");
    }
    await emit(this.host, "zitadel-signout", signedOut, { waitForListeners: true });
    this.loading = false;
    this.host.requestUpdate();
    return attached;
  }

  /**
   * Starts a read unless one is running or the host is detached; a host whose project does not
   * resolve yet waits for its next update.
   */
  private startRead(): void {
    if (!this.host.isConnected || this.currentRead) {
      return;
    }
    let resolved: Resolved;
    try {
      resolved = this.resolve();
    } catch {
      return;
    }
    this.readStartedAt = performance.now();
    this.readState = "running";
    this.signedOutIfReadFails = false;
    this.currentRead = new AbortController();
    void this.loadIdentity(resolved, this.currentRead.signal);
  }

  /**
   * Returns the id of the host's project, or `undefined` while no project is resolvable.
   */
  private projectId(): string | undefined {
    try {
      return this.resolve().project.projectId;
    } catch {
      return undefined;
    }
  }

  /**
   * Shows who is signed in. No session, or a live session of another project, leaves nobody to show
   * here.
   *
   * @param session - The session to show, or `null` for nobody.
   * @param noSession - Whether the server answered that there is no session for this host.
   */
  private show(session: SessionIdentity | null, noSession: boolean): void {
    const display = session?.user?.display ?? "";
    const identifier = session?.user?.identifier ?? "";
    const userId = session?.user_id ?? "";
    const changed =
      userId !== this.userId || display !== this.display || identifier !== this.identifier;
    this.display = display;
    this.identifier = identifier;
    this.userId = userId;
    this.signedOut = noSession;
    this.host.requestUpdate();
    if (changed) {
      this.onIdentityChanged?.();
    }
  }

  /**
   * Reads who is signed in and shows it. A read that was stopped drops its answer.
   *
   * @param resolved - The host's API client and project.
   * @param signal - Aborts once the read is stopped.
   * @returns Once the read has settled.
   */
  private async loadIdentity({ client, project }: Resolved, signal: AbortSignal): Promise<void> {
    try {
      let noSession = false;
      const session = await getSession(client, project).catch((error: unknown) => {
        if (isNoSession(error)) {
          noSession = true;
          return null;
        }
        throw error;
      });
      if (signal.aborted) {
        return;
      }
      if (this.errorMessage === FAILURE_MESSAGE.load) {
        this.errorMessage = "";
      }
      this.readState = "answered";
      this.show(session, noSession);
    } catch (error) {
      if (signal.aborted) {
        return;
      }
      this.readState = "failed";
      if (this.signedOutIfReadFails) {
        this.errorMessage = "";
        this.show(null, true);
        return;
      }
      const detail = sessionErrorDetail(error, "load");
      this.errorMessage = detail.message;
      this.host.requestUpdate();
      void emit(this.host, "zitadel-session-error", detail);
    }
  }
}
