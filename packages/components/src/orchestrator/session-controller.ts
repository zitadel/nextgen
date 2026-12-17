import type { ReactiveController, ReactiveControllerHost } from "lit";

import { ZITADEL_SESSION_CHANGED_EVENT } from "@zitadel/api/config";
import { ApiError, apiErrorCode } from "@zitadel/api/runtime/fetch";

import type { resolveApi } from "./resolve-api.js";
import { emit } from "../internal/emit.js";
import { REFUSED } from "../internal/sign-out-target.js";
import { Session, type SessionSnapshot } from "../state/domains/session/index.js";

type Resolved = ReturnType<typeof resolveApi>;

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
 * Shows one project's {@link SessionStore} in `<zitadel-session>` and `<zitadel-logout>`, and signs
 * out through it. The session store owns the read, the answer and the revoke, so this controller
 * holds only what the element renders.
 *
 * @fires {CustomEvent<ZitadelSignoutDetail>} zitadel-signout - The sign-out completed; carries the display and identifier.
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
   * The session store this attachment of the host shows. It is set once a project resolves, at
   * connect time or after a framework assigns `project`.
   */
  private session?: Session;

  /**
   * Stops hearing {@link SessionController.page}.
   */
  private unsubscribe?: () => void;

  /**
   * The read failure already reported, so one failure fires one `zitadel-session-error`.
   */
  private reported: unknown = null;

  /**
   * Whether the host keeps what it shows, to explain a `post-sign-out-url` it refused to open.
   */
  private refused = false;

  /**
   * Drops the error shown once another tab has changed the session. The session store reads again
   * by itself.
   */
  private readonly onSessionChanged = (): void => {
    this.errorMessage = "";
    this.host.requestUpdate();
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
   * Starts showing the session store.
   */
  hostConnected(): void {
    this.attach();
    document.addEventListener(ZITADEL_SESSION_CHANGED_EVENT, this.onSessionChanged);
  }

  /**
   * Stops showing the session store.
   */
  hostDisconnected(): void {
    this.unsubscribe?.();
    this.unsubscribe = undefined;
    this.session = undefined;
    document.removeEventListener(ZITADEL_SESSION_CHANGED_EVENT, this.onSessionChanged);
  }

  /**
   * Attaches once a project resolves after the host first rendered.
   */
  hostUpdated(): void {
    this.attach();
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
   * Signs out through the session store of the host's project, which fires `zitadel-signout` from the
   * host and navigates. A `redirectTo` that may not be opened still signs out, and is shown as the
   * error; a failure is shown too.
   *
   * @param redirectTo - Where to go once signed out, or `undefined` to stay.
   * @returns Whether `redirectTo` was refused after a sign-out that succeeded.
   */
  async signOut(redirectTo: string | undefined): Promise<boolean> {
    const allowed = redirectTo === undefined || Session.allows(redirectTo);
    this.loading = true;
    this.errorMessage = "";
    this.refused = !allowed;
    this.host.requestUpdate();
    try {
      await Session.of(this.resolve().project).signOut({
        redirectTo: allowed ? redirectTo : undefined,
        target: this.host,
        detail: { display: this.display, identifier: this.identifier },
        always: true,
      });
    } catch (error) {
      this.refused = false;
      const detail = sessionErrorDetail(error, "signout");
      this.errorMessage = detail.message;
      void emit(this.host, "zitadel-session-error", detail);
      return false;
    } finally {
      this.loading = false;
      this.host.requestUpdate();
    }
    if (this.refused) {
      this.errorMessage = REFUSED;
    }
    return this.refused;
  }

  /**
   * Subscribes to the session of the host's project and shows its answer, unless the host is
   * detached, already shows that session or has no project yet. A host that was given another
   * project lets go of the previous one and what it showed of it.
   */
  private attach(): void {
    if (!this.host.isConnected) {
      return;
    }
    let session: Session;
    try {
      session = Session.of(this.resolve().project);
    } catch {
      return;
    }
    if (session === this.session) {
      return;
    }
    if (this.session) {
      this.unsubscribe?.();
      this.errorMessage = "";
      this.refused = false;
      this.show(null, false);
    }
    this.session = session;
    this.reported = null;
    this.unsubscribe = session.subscribe(() => {
      this.apply(session.get());
    });
    void session.revalidate();
    this.apply(session.get());
  }

  /**
   * Renders what the session store says.
   *
   * @param state - The session store's state.
   */
  private apply(snapshot: SessionSnapshot): void {
    const user = snapshot.data?.user ?? null;
    if (this.refused) {
      if (!user || user.user_id === this.userId) {
        return;
      }
      this.refused = false;
      this.errorMessage = "";
    }
    if (snapshot.data) {
      this.show(user, !user && !snapshot.data.otherProject);
    }
    if (snapshot.status !== "failed") {
      this.reported = null;
      if (this.errorMessage === FAILURE_MESSAGE.load && !snapshot.refreshing) {
        this.errorMessage = "";
        this.host.requestUpdate();
      }
      return;
    }
    if (snapshot.refreshing || snapshot.error === this.reported) {
      return;
    }
    this.reported = snapshot.error;
    const detail = sessionErrorDetail(snapshot.error, "load");
    this.errorMessage = detail.message;
    this.host.requestUpdate();
    void emit(this.host, "zitadel-session-error", detail);
  }

  /**
   * Shows who is signed in. No session, or a live session of another project, leaves nobody to show
   * here.
   *
   * @param session - The session to show, or `null` for nobody.
   * @param noSession - Whether the server answered that there is no session for this host.
   */
  private show(session: NonNullable<SessionSnapshot["data"]>["user"], noSession: boolean): void {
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
}
