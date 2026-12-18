import type { ReactiveController, ReactiveControllerHost } from "lit";

import { ZITADEL_SESSION_CHANGED_EVENT } from "@zitadel/api/config";
import { ApiError, apiErrorCode } from "@zitadel/api/runtime/fetch";

import type { resolveApi } from "./resolve-api.js";
import { emit } from "../internal/emit.js";
import { REFUSED } from "../internal/sign-out-target.js";
import {
  Session,
  type SessionProject,
  type SessionSnapshot,
} from "../state/domains/session/index.js";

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
 * Shows one project's {@link Session} in `<zitadel-session>` and `<zitadel-logout>`, and signs
 * out through it. The session store owns the read, the answer and the revoke, so this controller
 * holds only what the element renders.
 *
 * @fires {CustomEvent<ZitadelSignoutDetail>} zitadel-signout - The sign-out completed; carries the display and identifier.
 * @fires {CustomEvent<ZitadelSessionErrorDetail>} zitadel-session-error - Loading the session or signing out failed with something other than the backend's no-session answer.
 */
export class SessionController implements ReactiveController {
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
   * The project the held session was found for, so an update that resolves the same project does not
   * look the session up again.
   */
  private projectOfSession?: SessionProject;

  /**
   * The identity the host was last told about, so it hears of a change once.
   */
  private shownIdentity = ["", "", ""].join("\n");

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

  /**
   * The user the session shows, or `null` for nobody.
   */
  private get user() {
    return this.session?.get().data?.user ?? null;
  }

  /**
   * The signed-in user's id, or an empty string.
   */
  get userId(): string {
    return this.user?.user_id ?? "";
  }

  /**
   * The signed-in user's display name, or an empty string.
   */
  get display(): string {
    return this.user?.user?.display ?? "";
  }

  /**
   * The signed-in user's identifier, or an empty string.
   */
  get identifier(): string {
    return this.user?.user?.identifier ?? "";
  }

  /**
   * `true` once the last read found no session for this host, so there is no one to show.
   */
  get signedOut(): boolean {
    const data = this.session?.get().data;
    return data !== undefined && data.user === null && !data.otherProject;
  }

  /**
   * `true` while the host explains a `post-sign-out-url` it refused to open, which it does after
   * the sign-out has already ended the session.
   */
  get refusedRedirect(): boolean {
    return this.errorMessage === REFUSED;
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
    this.host.requestUpdate();
    try {
      await Session.of(this.resolve().project).signOut({
        redirectTo: allowed ? redirectTo : undefined,
        target: this.host,
        detail: {
          display: this.display,
          identifier: this.identifier,
        },
        always: true,
      });
    } catch (error) {
      const detail = sessionErrorDetail(error, "signout");
      this.errorMessage = detail.message;
      void emit(this.host, "zitadel-session-error", detail);
      return false;
    } finally {
      this.loading = false;
      this.host.requestUpdate();
    }
    this.errorMessage = allowed ? "" : REFUSED;
    return !allowed;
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
    let project: SessionProject;
    try {
      project = this.resolve().project;
    } catch {
      return;
    }
    if (this.session && project === this.projectOfSession) {
      return;
    }
    const session = Session.of(project);
    if (session === this.session) {
      this.projectOfSession = project;
      return;
    }
    const switched = this.session !== undefined;
    if (this.session) {
      this.unsubscribe?.();
      this.errorMessage = "";
    }
    this.session = session;
    this.projectOfSession = project;
    if (switched) {
      this.announceIdentity();
    }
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
    if (snapshot.data?.user && this.refusedRedirect) {
      this.errorMessage = "";
    }
    if (snapshot.data) {
      this.announceIdentity();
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
   * Redraws the host, and tells it when the identity it shows is a different one.
   */
  private announceIdentity(): void {
    const identity = [this.userId, this.display, this.identifier].join("\n");
    this.host.requestUpdate();
    if (identity !== this.shownIdentity) {
      this.shownIdentity = identity;
      this.onIdentityChanged?.();
    }
  }
}
