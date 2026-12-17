import type { SessionIdentity } from "../orchestrator/api-client.js";

/**
 * Where a session stands.
 */
export const SessionStatus = {
  /**
   * No answer has arrived yet.
   */
  Loading: "loading",
  /**
   * Somebody is signed in.
   */
  Authenticated: "authenticated",
  /**
   * Nobody is signed in.
   */
  Unauthenticated: "unauthenticated",
  /**
   * The cookie holds a live session of another project, so there is nobody to show here.
   */
  OtherProject: "other-project",
  /**
   * No read has ever answered.
   */
  Error: "error",
} as const;

/**
 * One of the values of {@link SessionStatus}.
 */
export type SessionStatus = (typeof SessionStatus)[keyof typeof SessionStatus];

/**
 * What the page knows about one project's session. A state is never changed, only replaced.
 */
export class SessionState {
  /**
   * Where the session stands.
   */
  readonly status: SessionStatus;

  /**
   * The session, or `null` unless somebody is signed in.
   */
  readonly session: SessionIdentity | null;

  /**
   * What the latest read failed with, or `null`.
   */
  readonly error: unknown;

  /**
   * Whether a read is running over this answer.
   */
  readonly isRefreshing: boolean;

  /**
   * The state before any answer has arrived.
   */
  static readonly loading = Object.freeze(new SessionState(SessionStatus.Loading));

  /**
   * The state of a project nobody is signed in to.
   */
  static readonly signedOut = Object.freeze(new SessionState(SessionStatus.Unauthenticated));

  /**
   * The state of a project while the cookie belongs to another project.
   */
  static readonly otherProject = Object.freeze(new SessionState(SessionStatus.OtherProject));

  /**
   * @param status - Where the session stands.
   * @param session - The session, or `null` unless somebody is signed in.
   * @param error - What the latest read failed with, or `null`.
   * @param isRefreshing - Whether a read is running over this answer.
   */
  private constructor(
    status: SessionStatus,
    session: SessionIdentity | null = null,
    error: unknown = null,
    isRefreshing = false,
  ) {
    this.status = status;
    this.session = session;
    this.error = error;
    this.isRefreshing = isRefreshing;
  }

  /**
   * The state of a session somebody is signed in with.
   *
   * @param session - The session the server returned.
   * @returns The new state.
   */
  static authenticated(session: SessionIdentity): SessionState {
    return Object.freeze(new SessionState(SessionStatus.Authenticated, session));
  }

  /**
   * Whether two states say the same thing.
   *
   * @param left - One state.
   * @param right - The other state.
   * @returns `true` when nothing differs.
   */
  static equal(left: SessionState, right: SessionState): boolean {
    return (
      left.status === right.status &&
      left.session === right.session &&
      left.error === right.error &&
      left.isRefreshing === right.isRefreshing
    );
  }

  /**
   * This state while a read is running over it. There is nothing to refresh while loading.
   *
   * @returns The new state.
   */
  refreshing(): SessionState {
    if (this.status === SessionStatus.Loading) {
      return this;
    }
    return new SessionState(this.status, this.session, this.error, true);
  }

  /**
   * This state after a read failed. An answer the server gave earlier is kept.
   *
   * @param error - What the read failed with.
   * @returns The new state.
   */
  failed(error: unknown): SessionState {
    if (this.status === SessionStatus.Loading || this.status === SessionStatus.Error) {
      return new SessionState(SessionStatus.Error, null, error);
    }
    return new SessionState(this.status, this.session, error);
  }
}
