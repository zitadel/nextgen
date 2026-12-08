import type { ReactiveController, ReactiveControllerHost } from "lit";

import { ZITADEL_SESSION_CHANGED_EVENT } from "@zitadel/api/config";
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
function isNoSession(error: unknown): boolean {
  if (!(error instanceof ApiError)) {
    return false;
  }
  const code = apiErrorCode(error);
  return (
    (error.status === 401 && code === "auth.unauthorized") ||
    (error.status === 404 && code === "sess.not_found")
  );
}

/**
 * Whether a tab reloads after a read: it showed a user, and the session now names nobody or someone
 * else, because another tab signed out or in. The reload hands the page to the app's own route
 * guard, so a signed-out visitor leaves a protected page and nobody sees a page rendered for another
 * user. A tab that showed nobody has nothing to hide and stays, so a page's first read never reloads.
 *
 * @param shown - The id of the user this tab showed, or an empty string for nobody.
 * @param now - The id of the user the session names now, or an empty string for nobody.
 * @returns Whether the tab reloads.
 */
export function shownUserLeft(shown: string, now: string): boolean {
  return shown !== "" && now !== shown;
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
 * and `<zitadel-logout>`: one `GET /sessions/me` once a project is resolvable,
 * and `DELETE /sessions/me` that fires `zitadel-signout` on success.
 *
 * @fires {CustomEvent<ZitadelSignoutDetail>} zitadel-signout - The session was revoked; carries the display and identifier.
 * @fires {CustomEvent<ZitadelSessionErrorDetail>} zitadel-session-error - Loading the session or signing out failed with something other than the backend's no-session answer.
 */
export class SessionController implements ReactiveController {
  display = "";

  identifier = "";

  userId = "";

  loading = false;

  errorMessage = "";

  /**
   * Whether the current read has started. The read waits until a project resolves, at connect time
   * or once a framework assigns `project` after mounting, and starts again once the host is
   * attached again or another tab changes the session.
   */
  private identityRequested = false;

  /**
   * Counts the identity reads started, so a read that a newer read, a
   * sign-out or the host's removal replaces drops its answer.
   */
  private identityReads = 0;

  /**
   * Reads the identity again once another tab has changed the session. A sign-out running in this
   * tab owns the page until it finishes, so the change is left to it.
   *
   * @returns Nothing; the read runs in the background.
   */
  private readonly onSessionChanged = (): void => {
    if (this.loading) {
      return;
    }
    this.readIdentityAgain();
  };

  /**
   * @param resolve Returns the host's project and API handle, throwing while no
   *   project is resolvable.
   * @param onIdentitySettled Runs after the identity fetch resolves or fails.
   */
  private readonly host: ReactiveControllerHost & HTMLElement;
  private readonly resolve: () => Resolved;
  private readonly onIdentitySettled?: () => void;

  constructor(
    host: ReactiveControllerHost & HTMLElement,
    resolve: () => Resolved,
    onIdentitySettled?: () => void,
  ) {
    this.host = host;
    this.resolve = resolve;
    this.onIdentitySettled = onIdentitySettled;
    host.addController(this);
  }

  /**
   * Reads the identity and starts hearing other tabs' session changes.
   */
  hostConnected(): void {
    this.maybeLoadIdentity();
    document.addEventListener(ZITADEL_SESSION_CHANGED_EVENT, this.onSessionChanged);
  }

  /**
   * Stops hearing other tabs and drops the answer of a read still running, so a removed host never
   * reloads the page an app moved on to. Attaching it again reads afresh.
   */
  hostDisconnected(): void {
    this.identityReads++;
    document.removeEventListener(ZITADEL_SESSION_CHANGED_EVENT, this.onSessionChanged);
    this.identityRequested = false;
  }

  /**
   * Starts the read once a project resolves after the host first rendered.
   */
  hostUpdated(): void {
    this.maybeLoadIdentity();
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
   * The revoke is sent whatever the identity read found, since the cookie may
   * have changed since: a session that is already gone, or one of another
   * project that the server refuses to revoke, leaves nobody signed in here, so
   * sign-out completes and the other project's session stays.
   */
  async signOut(onRevoked?: () => void): Promise<boolean> {
    this.identityReads++;
    this.loading = true;
    this.errorMessage = "";
    this.host.requestUpdate();

    try {
      const { client, project } = this.resolve();
      await revokeSession(client, project.projectId);
    } catch (error) {
      const detail = sessionErrorDetail(error, "signout");
      this.errorMessage = detail.message;
      this.loading = false;
      this.host.requestUpdate();
      void emit(this.host, "zitadel-session-error", detail);
      this.readIdentityAgain();
      return false;
    }

    onRevoked?.();
    SessionBroadcast.shared()?.announce("signed-out");
    await emit(
      this.host,
      "zitadel-signout",
      { display: this.display, identifier: this.identifier },
      { waitForListeners: true },
    );
    this.loading = false;
    this.host.requestUpdate();
    return true;
  }

  /**
   * Forgets the last read and starts a new one, for when what the page shows may be out of date.
   */
  private readIdentityAgain(): void {
    this.identityRequested = false;
    this.maybeLoadIdentity();
  }

  /**
   * Starts a read unless one has started or the host is detached; a host whose project does not
   * resolve yet waits for its next update.
   */
  private maybeLoadIdentity(): void {
    if (!this.host.isConnected || this.identityRequested) {
      return;
    }
    let resolved: Resolved;
    try {
      resolved = this.resolve();
    } catch {
      return;
    }
    this.identityRequested = true;
    void this.loadIdentity(resolved);
  }

  /**
   * Reads who is signed in and shows it, reloading the page when the user it showed is gone. A read
   * that a newer read, a sign-out or the host's removal replaced drops its answer.
   *
   * @param resolved - The host's API client and project.
   * @returns Once the read has settled.
   */
  private async loadIdentity({ client, project }: Resolved): Promise<void> {
    const read = ++this.identityReads;
    try {
      const session = await getSession(client, project.projectId).catch((error: unknown) => {
        if (isNoSession(error)) {
          return null;
        }
        throw error;
      });
      if (read !== this.identityReads) {
        return;
      }
      if (this.errorMessage === FAILURE_MESSAGE.load) {
        this.errorMessage = "";
      }
      if (shownUserLeft(this.userId, session?.user_id ?? "")) {
        window.location.reload();
        return;
      }
      // No session, or a live session of another project: nobody to show here.
      if (session === null) {
        this.clearIdentity();
        return;
      }
      this.display = session.user?.display ?? "";
      this.identifier = session.user?.identifier ?? "";
      this.userId = session.user_id ?? "";
      this.host.requestUpdate();
    } catch (error) {
      if (read !== this.identityReads) {
        return;
      }
      const detail = sessionErrorDetail(error, "load");
      this.errorMessage = detail.message;
      this.host.requestUpdate();
      void emit(this.host, "zitadel-session-error", detail);
    } finally {
      this.onIdentitySettled?.();
    }
  }
}
