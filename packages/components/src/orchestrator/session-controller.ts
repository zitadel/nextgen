import type { ReactiveController, ReactiveControllerHost } from "lit";

import { ZITADEL_SESSION_CHANGED_EVENT } from "@zitadel/api/config";
import { ApiError, apiErrorCode } from "@zitadel/api/runtime/fetch";

import type { resolveApi } from "./resolve-api.js";
import { emit } from "../internal/emit.js";
import { type PageSession, type PageSessionState, pageSession } from "../session/page-session.js";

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
 * Shows one project's {@link PageSession} in `<zitadel-session>` and `<zitadel-logout>`, and signs
 * out through it. The page session owns the read, the answer and the revoke, so this controller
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
   * The page session this attachment of the host shows. It is set once a project resolves, at
   * connect time or after a framework assigns `project`.
   */
  private page?: PageSession;

  /**
   * Stops hearing {@link SessionController.page}.
   */
  private unsubscribe?: () => void;

  /**
   * The read failure already reported, so one failure fires one `zitadel-session-error`.
   */
  private reported: unknown = null;

  /**
   * Whether the host's own sign-out is running. The host decides what it shows until that ends,
   * since it may be about to leave the page or to explain why it cannot.
   */
  private signingOut = false;

  /**
   * Drops the error shown once another tab has changed the session. The page session reads again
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
   * Starts showing the page session.
   */
  hostConnected(): void {
    this.attach();
    document.addEventListener(ZITADEL_SESSION_CHANGED_EVENT, this.onSessionChanged);
  }

  /**
   * Stops showing the page session.
   */
  hostDisconnected(): void {
    this.unsubscribe?.();
    this.unsubscribe = undefined;
    this.page = undefined;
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
   * Shows what the page session says, once the host's own sign-out is over and the host stays on
   * the page. That is signed out, unless the user signed in again meanwhile.
   */
  showSession(): void {
    if (this.page) {
      this.apply(this.page.getState());
    } else {
      this.clearIdentity();
    }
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
   * Signs out through the page session of the host's project, then fires `zitadel-signout` (after
   * `onRevoked`). A session that is already gone, or one of another project, leaves nobody signed in
   * here, so sign-out completes too.
   *
   * @param onRevoked - Called once the revoke call has resolved, before
   *   `zitadel-signout` fires; `<zitadel-logout>` uses it to close its menu.
   * @returns `true` when the host was attached when the revoke answered, also if showing the user
   *   as signed out has removed it since; `false` when the revoke failed or the host was removed
   *   before that, so the caller does not navigate a page it has left.
   */
  async signOut(onRevoked?: () => void): Promise<boolean> {
    this.loading = true;
    this.errorMessage = "";
    this.host.requestUpdate();
    const signedOut = { display: this.display, identifier: this.identifier };

    this.signingOut = true;
    let attached = false;
    let listeners = Promise.resolve();
    try {
      await pageSession(this.resolve().project).signOut(undefined, {
        beforePublish: () => {
          attached = this.host.isConnected;
          onRevoked?.();
          listeners = emit(this.host, "zitadel-signout", signedOut, { waitForListeners: true });
        },
      });
    } catch (error) {
      this.signingOut = false;
      if (this.page) {
        this.apply(this.page.getState());
      }
      const detail = sessionErrorDetail(error, "signout");
      this.errorMessage = detail.message;
      this.loading = false;
      this.host.requestUpdate();
      void emit(this.host, "zitadel-session-error", detail);
      return false;
    }

    try {
      await listeners;
    } finally {
      this.signingOut = false;
    }
    this.loading = false;
    this.host.requestUpdate();
    return attached;
  }

  /**
   * Subscribes to the page session of the host's project and shows its answer, unless the host is
   * detached, already subscribed or has no project yet. The answer is checked again quietly: a
   * loud refresh would set `isRefreshing` for the hooks, and an app that hides the element while
   * refreshing would mount it forever. A retry of a failed read that fails again publishes nothing,
   * so that failure is reported here.
   */
  private attach(): void {
    if (!this.host.isConnected || this.page) {
      return;
    }
    let page: PageSession;
    try {
      page = pageSession(this.resolve().project);
    } catch {
      return;
    }
    this.page = page;
    this.reported = page.getState().error;
    this.unsubscribe = page.subscribe((state) => {
      this.apply(state);
    });
    const failedBefore = page.getState().status === "error";
    void page.revalidate().then(() => {
      if (failedBefore && this.page === page) {
        this.reported = null;
        this.apply(page.getState());
      }
    });
    this.apply(page.getState());
  }

  /**
   * Renders what the page session says.
   *
   * @param state - The page session's state.
   */
  private apply(state: PageSessionState): void {
    if (this.signingOut) {
      return;
    }
    if (state.status === "authenticated") {
      this.show(state.session, false);
    } else if (state.status === "unauthenticated") {
      this.show(null, true);
    } else if (state.status === "other-project") {
      this.show(null, false);
    }
    if (state.error === null) {
      this.reported = null;
      if (this.errorMessage === FAILURE_MESSAGE.load && !state.isRefreshing) {
        this.errorMessage = "";
        this.host.requestUpdate();
      }
      return;
    }
    if (state.isRefreshing || state.error === this.reported) {
      return;
    }
    this.reported = state.error;
    const detail = sessionErrorDetail(state.error, "load");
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
  private show(session: PageSessionState["session"], noSession: boolean): void {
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
