import type { ReactiveController, ReactiveControllerHost } from "lit";

import { ApiError, apiErrorCode } from "@zitadel/api/runtime/fetch";

import { getSession, revokeSession, type SessionIdentity } from "./api-client.js";
import type { resolveApi } from "./resolve-api.js";
import { emit } from "../internal/emit.js";

type Resolved = ReturnType<typeof resolveApi>;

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
 * The signed-in identity and the sign-out call shared by `<zitadel-session>`
 * and `<zitadel-logout>`: one `GET /sessions/me` once a project is resolvable,
 * and `DELETE /sessions/me` that fires `zitadel-signout` on success. A visitor
 * the backend says has no session is `signed-out`, so the host can stop
 * offering a sign-out to nobody; any other failure keeps the host's surface
 * and sets `errorMessage`.
 *
 * @fires {CustomEvent<ZitadelSignoutDetail>} zitadel-signout - The session was revoked; carries the display and identifier.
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

  private readonly host: ReactiveControllerHost & HTMLElement;
  private readonly resolve: () => Resolved;
  private readonly onIdentitySettled?: () => void;

  /**
   * @param host The element the controller renders for.
   * @param resolve Returns the host's project and API handle, throwing while no
   *   project is resolvable.
   * @param onIdentitySettled Runs after the identity fetch resolves or fails.
   */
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
      if (!isNoSession(error)) {
        const message = error instanceof Error ? error.message : "";
        this.errorMessage = message || "Sign-out failed. Please try again.";
        this.loading = false;
        this.host.requestUpdate();
        return false;
      }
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
    try {
      const session = (await getSession(
        client,
        project.projectId,
      )) as Partial<SessionIdentity> | null;
      if (session === null) {
        // A live session of another project: not this app's to show, and not
        // an answer that nobody is signed in, so the surface stays.
      } else {
        // A 200 without the session JSON's `session_id` (an SPA host's `index.html`
        // served for an unrewritten proxy path) did not come from the backend.
        if (typeof session.session_id !== "string") {
          throw new Error("Could not load the session: the response is not a session.");
        }
        this.display = session.user?.display ?? "";
        this.identifier = session.user?.identifier ?? "";
        this.userId = session.user_id ?? "";
        this.state = this.userId ? "signed-in" : "signed-out";
      }
    } catch (error) {
      if (isNoSession(error)) {
        this.state = "signed-out";
      } else {
        // An outage, not an answer: keep the surface and say what went wrong.
        const message = error instanceof Error ? error.message : "";
        this.errorMessage = message || "Could not load the session. Please try again.";
      }
    }
    this.host.requestUpdate();
    this.onIdentitySettled?.();
  }
}
