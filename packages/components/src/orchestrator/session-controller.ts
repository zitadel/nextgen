import type { ReactiveController, ReactiveControllerHost } from "lit";

import { ApiError, apiErrorCode } from "@zitadel/api/runtime/fetch";

import { getSession, revokeSession, type SessionIdentity } from "./api-client.js";
import type { resolveApi } from "./resolve-api.js";
import { emit } from "../internal/emit.js";

type Resolved = ReturnType<typeof resolveApi>;

/**
/**
 * What the host knows about the visitor's session:
 *
 * - `unknown` until the identity request settles, while no project is
 *   configured, or when the request failed without the backend answering (see
 *   {@link isNoSession}): the session may well be fine, so the host keeps its
 *   surface and shows the error;
 * - `signed-in` once `GET /sessions/me` named a user;
 * - `signed-out` when the backend answered that there is no session, or named
 *   no user.
 */
export type SessionState = "unknown" | "signed-in" | "signed-out";

/**
 * The backend itself answered that the request carries no live session: a
 * `401` with its `auth.unauthorized` code (a missing, invalid, expired or
 * revoked cookie) or a `404` with `sess.not_found`. A gateway, a WAF, an
 * ingress default backend or a wrong base path answers 401 and 404 too, but
 * without the backend's code. That says nothing about the session, so it is an
 * error like a 5xx. The server SDKs decide a session check the same way.
 */
function isNoSession(error: unknown): boolean {
  if (!(error instanceof ApiError)) return false;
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

export interface SessionControllerOptions {
  /** Runs after the identity fetch resolves or fails. */
  readonly onIdentitySettled?: () => void;
  /** Runs when the identity request finds that the visitor has no session. */
  readonly onSessionMissing?: () => void;
}

/**
 * The signed-in identity and the sign-out call shared by `<zitadel-session>`
 * and `<zitadel-logout>`: one `GET /sessions/me` once a project is resolvable,
 * and `DELETE /sessions/me` that fires `zitadel-signout` on success. A visitor
 * the backend says has no session is `signed-out`, so the host can stop
 * offering a sign-out to nobody; any other failure keeps the host's surface
 * and sets `errorMessage`.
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

  state: SessionState = "unknown";

  // One-shot guard: the fetch runs once config is resolvable, at connect time
  // or after a framework assigns `project` post-mount.
  private identityRequested = false;

  // The "no session" answer settled while the host was detached: it must not
  // act for the page then (the redirect would leave a page the card is not on),
  // so it is replayed once the host is back.
  private missedSessionMissing = false;

  private readonly host: ReactiveControllerHost & HTMLElement;
  private readonly resolve: () => Resolved;
  private readonly options: SessionControllerOptions;

  /**
   * @param resolve Returns the host's project and API handle, throwing while no
   *   project is resolvable.
   */
  constructor(
    host: ReactiveControllerHost & HTMLElement,
    resolve: () => Resolved,
    options: SessionControllerOptions = {},
  ) {
    this.host = host;
    this.resolve = resolve;
    this.options = options;
    host.addController(this);
  }

  hostConnected(): void {
    if (this.missedSessionMissing) {
      this.missedSessionMissing = false;
      this.options.onSessionMissing?.();
    }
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
   * `true` on success. The backend answering that there is no session (see
   * {@link isNoSession}) means it is already gone, which is what signing out
   * asks for, so it succeeds the same way. Any other failure, a gateway's 401
   * or 404 included, revoked nothing: it sets `errorMessage` and resolves
   * `false`. The revoke is sent whatever the identity read found, since the
   * cookie may have changed since: one of another project that the server
   * refuses to revoke leaves nobody signed in here, so sign-out completes and
   * the other project's session stays.
   */
  async signOut(onRevoked?: () => void): Promise<boolean> {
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
      return false;
    }

    this.loading = false;
    this.host.requestUpdate();
    onRevoked?.();
    await emit(
      this.host,
      "zitadel-signout",
      { display: this.display, identifier: this.identifier },
      { waitForListeners: true },
    );
    return true;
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
    let missing: boolean;
    try {
      const session = (await getSession(
        client,
        project.projectId,
      )) as Partial<SessionIdentity> | null;
      if (session === null) {
        // A live session of another project: not this app's to show, and not
        // an answer that nobody is signed in, so the surface stays.
        missing = false;
      } else {
        // A 200 without the session JSON's non-empty `session_id` (an SPA host's
        // `index.html` served for an unrewritten proxy path, a proxy's `{}`, an empty
        // id) did not come from the backend. The server SDKs reject the same bodies.
        if (typeof session.session_id !== "string" || session.session_id === "") {
          throw new Error("Could not load the session: the response is not a session.");
        }
        this.display = session.user?.display ?? "";
        this.identifier = session.user?.identifier ?? "";
        this.userId = session.user_id ?? "";
        missing = !this.userId;
        this.state = missing ? "signed-out" : "signed-in";
      }
    } catch (error) {
      missing = isNoSession(error);
      if (missing) {
        this.state = "signed-out";
      } else {
        // An outage, not an answer: keep the surface and say what went wrong.
        const detail = sessionErrorDetail(error, "load");
        this.errorMessage = detail.message;
        void emit(this.host, "zitadel-session-error", detail);
      }
    }
    this.host.requestUpdate();
    this.options.onIdentitySettled?.();
    if (missing) this.notifyMissing();
  }

  private notifyMissing(): void {
    if (this.host.isConnected) this.options.onSessionMissing?.();
    else this.missedSessionMissing = true;
  }
}
