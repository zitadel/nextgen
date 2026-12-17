import type { ReactiveController, ReactiveControllerHost } from "lit";

import { ZITADEL_SESSION_CHANGED_EVENT } from "@zitadel/api/config";
import { AuthUnauthorizedError, SessNotFoundError } from "@zitadel/api/generated/errors";
import { ApiError, apiErrorCode } from "@zitadel/api/runtime/fetch";

import { getSession, revokeSession } from "./api-client.js";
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
export function isNoSession(error: unknown): boolean {
  return error instanceof AuthUnauthorizedError || error instanceof SessNotFoundError;
}

/**
 * The locale key of the fixed message each failed phase shows. The request's own text (its method,
 * URL and project) stays out of the UI and the event, so a server error reads the same whatever
 * the request was.
 */
const FAILURE_KEY = {
  load: "account.session.error",
  signout: "account.session.signout_error",
} as const;

type SessionPhase = keyof typeof FAILURE_KEY;

/**
 * Describes a failed session request for the `zitadel-session-error` event. The `message` is the
 * text the widget shows; `status` and `code` are set when the server answered with an error.
 *
 * @param error - What the request rejected with.
 * @param phase - Whether the identity load or the sign-out failed.
 * @param message - The text of the failure in the language of the element.
 * @returns The detail: `{ status?, code?, message, phase }`.
 */
function sessionErrorDetail(
  error: unknown,
  phase: SessionPhase,
  message: string,
): { status?: number; code?: string; message: string; phase: SessionPhase } {
  if (error instanceof ApiError) {
    return { status: error.status, code: apiErrorCode(error), message, phase };
  }
  return { message, phase };
}

/**
 * The signed-in identity and the sign-out call shared by `<zitadel-session>`,
 * `<zitadel-logout>` and `<zitadel-my-profile>`: `GET /projects/{project_id}/sessions/me` once a
 * project is resolvable, again on re-attach and on `zitadel-session-changed`, and
 * `DELETE /projects/{project_id}/sessions/me` that fires `zitadel-signout` on success.
 *
 * @fires {CustomEvent<ZitadelSignoutDetail>} zitadel-signout - The session was revoked; carries the display and identifier.
 * @fires {CustomEvent<ZitadelSessionErrorDetail>} zitadel-session-error - Loading the session or signing out failed with something other than the backend's no-session answer.
 */
export class SessionController implements ReactiveController {
  display = "";

  identifier = "";

  userId = "";

  /**
   * Whether the signed-out visitor's account was deleted, as opposed to signed out.
   */
  deleted = false;

  /**
   * `true` once the last read found no session for this host, so there is no one to show.
   */
  signedOut = false;

  loading = false;

  private errorKey = "";

  /**
   * The read of who is signed in for this attachment of the host. A stopped read drops its answer,
   * and no other starts until it is reset. A read waits until a project resolves, at connect time
   * or once a framework assigns `project` after mounting.
   */
  private currentRead?: AbortController;

  /**
   * Drops the error shown and reads the identity again once another tab has changed the session.
   *
   * @returns Nothing; the read runs in the background.
   */
  private readonly onSessionChanged = (): void => {
    this.errorKey = "";
    this.currentRead?.abort();
    this.currentRead = undefined;
    this.startRead();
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
   * The text of a locale key in the language of the host.
   */
  private readonly text: (key: string) => string;

  /**
   * Runs after a read of the identity has answered or failed.
   */
  private readonly onIdentitySettled?: () => void;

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
    text: (key: string) => string,
    onIdentityChanged?: () => void,
    onIdentitySettled?: () => void,
  ) {
    this.host = host;
    this.resolve = resolve;
    this.text = text;
    this.onIdentityChanged = onIdentityChanged;
    this.onIdentitySettled = onIdentitySettled;
    host.addController(this);
  }

  /**
   * Reads who is signed in again, as after another part of the page ended the session.
   */
  reread(): void {
    this.onSessionChanged();
  }

  /**
   * Reads the identity and starts hearing other tabs' session changes.
   */
  hostConnected(): void {
    this.startRead();
    document.addEventListener(ZITADEL_SESSION_CHANGED_EVENT, this.onSessionChanged);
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

  /**
   * The text of the last failure in the language the host has now, or an empty string.
   *
   * @returns The text to show.
   */
  get errorMessage(): string {
    return this.errorKey ? this.text(this.errorKey) : "";
  }

  /**
   * Shows the text of a locale key as the failure.
   *
   * @param key - The locale key of the failure.
   */
  fail(key: string): void {
    this.errorKey = key;
    this.host.requestUpdate();
  }

  clearError(): void {
    this.errorKey = "";
    this.host.requestUpdate();
  }

  /**
   * Forgets the identity the last read named, so a host that renders only for
   * a signed-in visitor stops rendering once the session is revoked.
   *
   * @param deleted - Whether the account was deleted, so the signed-out state says so.
   */
  clearIdentity(deleted = false): void {
    this.display = "";
    this.identifier = "";
    this.userId = "";
    this.deleted = deleted;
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
    this.errorKey = "";
    this.host.requestUpdate();
    // Another tab's change can clear the identity while the revoke runs.
    const signedOut = { display: this.display, identifier: this.identifier };

    let ended: boolean;
    try {
      const { client, project } = this.resolve();
      ended = await revokeSession(client, project);
    } catch (error) {
      const detail = sessionErrorDetail(error, "signout", this.text(FAILURE_KEY.signout));
      this.errorKey = FAILURE_KEY[detail.phase];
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
    this.currentRead = new AbortController();
    void this.loadIdentity(resolved, this.currentRead.signal);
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
      if (this.errorKey === FAILURE_KEY.load) {
        this.errorKey = "";
      }
      // No session, or a live session of another project, leaves nobody to show here.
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
      this.onIdentitySettled?.();
    } catch (error) {
      if (signal.aborted) {
        return;
      }
      const detail = sessionErrorDetail(error, "load", this.text(FAILURE_KEY.load));
      this.errorKey = FAILURE_KEY[detail.phase];
      this.host.requestUpdate();
      void emit(this.host, "zitadel-session-error", detail);
      this.onIdentitySettled?.();
    }
  }
}
