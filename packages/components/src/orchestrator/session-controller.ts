import type { ReactiveController, ReactiveControllerHost } from "lit";

import { ApiError, apiErrorCode } from "@zitadel/api/runtime/fetch";

import { getSession, revokeSession, type SessionIdentity } from "./api-client.js";
import { ConnectedWork, type WorkOutcome } from "./connected-work.js";
import type { resolveApi } from "./resolve-api.js";
import { emit } from "../internal/emit.js";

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
   * The host's connected lifetime: every session request and every navigation after one goes
   * through it, so a widget that left the page neither acts on a late answer nor navigates.
   */
  readonly work: ConnectedWork;

  // One-shot guard: the fetch runs once config is resolvable, at connect time
  // or after a framework assigns `project` post-mount. Reset when a move in the
  // DOM aborted a request, so the identity is read again on reconnect.
  private identityRequested = false;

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
    // Added before this controller, so its lifetime is renewed before `hostConnected` reads it.
    this.work = new ConnectedWork(host, () => this.resume());
    host.addController(this);
  }

  hostConnected(): void {
    this.maybeLoadIdentity();
  }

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
   * It resolves `false` too when the widget left the page, or was moved in the
   * DOM, before the revoke answered or the `zitadel-signout` listeners finished,
   * so the caller navigates only from the lifetime that signed out.
   * The revoke is sent whatever the identity read found, since the cookie may
   * have changed since: a session that is already gone, or one of another
   * project that the server refuses to revoke, leaves nobody signed in here, so
   * sign-out completes and the other project's session stays.
   */
  async signOut(onRevoked?: () => void): Promise<boolean> {
    this.loading = true;
    this.errorMessage = "";
    this.host.requestUpdate();

    try {
      const { client, project } = this.resolve();
      const outcome = await this.work.run(
        (signal) => revokeSession(client, project.projectId, signal),
        "signout",
      );
      if (!outcome.current) {
        return false;
      }
    } catch (error) {
      const detail = sessionErrorDetail(error, "signout");
      this.errorMessage = detail.message;
      this.loading = false;
      this.host.requestUpdate();
      void emit(this.host, "zitadel-session-error", detail);
      return false;
    }

    this.loading = false;
    this.host.requestUpdate();
    onRevoked?.();
    // Tracked as work: a listener whose wait spans a move must not let the widget navigate in its
    // next lifetime. The move's resume reads the identity again, which finds the session gone.
    const waited = await this.work.run(() =>
      emit(
        this.host,
        "zitadel-signout",
        { display: this.display, identifier: this.identifier },
        { waitForListeners: true },
      ),
    );
    return waited.current;
  }

  /**
   * Readies the controller to redo what a move in the DOM aborted: the sign-out button is usable
   * again and the identity is read afresh, since the session may have changed meanwhile.
   *
   * @returns Nothing.
   */
  private resume(): void {
    this.loading = false;
    this.identityRequested = false;
    this.host.requestUpdate();
  }

  private maybeLoadIdentity(): void {
    if (this.identityRequested) return;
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
   * Reads who is signed in and shows it. An answer that arrives after the host left the page, or
   * after a newer read started, is dropped: it neither changes the identity nor reports an error.
   *
   * @param resolved - The host's project and API handle.
   * @returns Once the read has settled.
   */
  private async loadIdentity({ client, project }: Resolved): Promise<void> {
    let outcome: WorkOutcome<SessionIdentity | null>;
    try {
      outcome = await this.work.run(
        (signal) => getSession(client, project.projectId, signal),
        "identity",
      );
    } catch (error) {
      if (isNoSession(error)) {
        this.clearIdentity();
      } else {
        const detail = sessionErrorDetail(error, "load");
        this.errorMessage = detail.message;
        this.host.requestUpdate();
        void emit(this.host, "zitadel-session-error", detail);
      }
      this.onIdentitySettled?.();
      return;
    }
    if (!outcome.current) {
      return;
    }
    const session = outcome.value;
    // A live session of another project: nobody to show here. A read that redoes one a move
    // aborted may find the session gone, so a shown identity is cleared then too.
    if (session === null) {
      this.clearIdentity();
    } else {
      this.display = session.user?.display ?? "";
      this.identifier = session.user?.identifier ?? "";
      this.userId = session.user_id ?? "";
      this.host.requestUpdate();
    }
    this.onIdentitySettled?.();
  }
}
