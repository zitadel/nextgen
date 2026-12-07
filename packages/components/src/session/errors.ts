import { ApiError, apiErrorCode } from "@zitadel/api/runtime/fetch";

/**
 * The step of a session element that failed: reading who is signed in, or ending the session.
 */
export type SessionPhase = "load" | "signout";

/**
 * The fixed message each failed {@link SessionPhase} shows.
 *
 * @remarks
 * The request's own text (its method, URL and project) stays out of the UI and the event, so a
 * server error reads the same whatever the request was.
 */
export const SESSION_FAILURE_MESSAGE: Readonly<Record<SessionPhase, string>> = {
  load: "Could not load the session. Please try again.",
  signout: "Sign-out failed. Please try again.",
};

/**
 * The detail of a `zitadel-session-error` event.
 */
export interface SessionErrorDetail {
  /**
   * The HTTP status, when the server answered with an error.
   */
  readonly status?: number;
  /**
   * The server's error code, when its answer carried one.
   */
  readonly code?: string;
  /**
   * The text the element shows.
   */
  readonly message: string;
  /**
   * The step that failed.
   */
  readonly phase: SessionPhase;
}

/**
 * Tells whether a rejected session request is the backend's own "no live session" answer.
 *
 * @remarks
 * That answer is a `401` with its `auth.unauthorized` code or a `404` with `sess.not_found`. A
 * gateway's 401 or 404 without the backend's code says nothing about the session, so it counts as
 * an error like a 5xx.
 *
 * @param error - What the session request rejected with.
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
 * Describes a failed session request for the `zitadel-session-error` event.
 *
 * @param error - What the request rejected with.
 * @param phase - Whether the identity load or the sign-out failed.
 * @returns The detail, with the status and code only where the server answered with an error.
 */
export function describeSessionFailure(error: unknown, phase: SessionPhase): SessionErrorDetail {
  const message = SESSION_FAILURE_MESSAGE[phase];
  if (error instanceof ApiError) {
    return { status: error.status, code: apiErrorCode(error), message, phase };
  }
  return { message, phase };
}
