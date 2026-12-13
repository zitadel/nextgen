import type { ReactiveController, ReactiveControllerHost } from "lit";

import { ApiError, apiErrorCode } from "@zitadel/api/runtime/fetch";

import { getSession, revokeSession } from "./api-client.js";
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
export function isNoSession(error: unknown): boolean {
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
 * `<zitadel-logout>` and `<zitadel-my-profile>`: one `GET /sessions/me` once a project is resolvable,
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

  private errorKey = "";

  // One-shot guard: the fetch runs once config is resolvable, at connect time
  // or after a framework assigns `project` post-mount.
  private identityRequested = false;

  /**
   * @param resolve Returns the host's project and API handle, throwing while no
   *   project is resolvable.
   * @param text The text of a locale key in the language of the host.
   * @param onIdentitySettled Runs after the identity fetch resolves or fails.
   */
  private readonly host: ReactiveControllerHost & HTMLElement;
  private readonly resolve: () => Resolved;
  private readonly text: (key: string) => string;
  private readonly onIdentitySettled?: () => void;

  constructor(
    host: ReactiveControllerHost & HTMLElement,
    resolve: () => Resolved,
    text: (key: string) => string,
    onIdentitySettled?: () => void,
  ) {
    this.host = host;
    this.resolve = resolve;
    this.text = text;
    this.onIdentitySettled = onIdentitySettled;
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
   * sign-out completes and the other project's session stays.
   */
  async signOut(onRevoked?: () => void): Promise<boolean> {
    this.loading = true;
    this.errorKey = "";
    this.host.requestUpdate();

    try {
      const { client, project } = this.resolve();
      await revokeSession(client, project.projectId);
    } catch (error) {
      const detail = sessionErrorDetail(error, "signout", this.text(FAILURE_KEY.signout));
      this.errorKey = FAILURE_KEY[detail.phase];
      this.loading = false;
      this.host.requestUpdate();
      void emit(this.host, "zitadel-session-error", detail);
      return false;
    }

    this.loading = false;
    this.host.requestUpdate();
    const attached = this.host.isConnected;
    onRevoked?.();
    await emit(
      this.host,
      "zitadel-signout",
      { display: this.display, identifier: this.identifier },
      { waitForListeners: true },
    );
    return attached;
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

  private async loadIdentity({ client, project }: Resolved): Promise<void> {
    try {
      const session = await getSession(client, project.projectId);
      // A live session of another project: nobody to show here.
      if (session === null) return;
      this.display = session.user?.display ?? "";
      this.identifier = session.user?.identifier ?? "";
      this.userId = session.user_id ?? "";
      this.host.requestUpdate();
    } catch (error) {
      if (!isNoSession(error)) {
        const detail = sessionErrorDetail(error, "load", this.text(FAILURE_KEY.load));
        this.errorKey = FAILURE_KEY[detail.phase];
        this.host.requestUpdate();
        void emit(this.host, "zitadel-session-error", detail);
      }
    } finally {
      this.onIdentitySettled?.();
    }
  }
}
