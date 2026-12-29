/**
 * Thin wrappers around the orval-generated `@zitadel/api` fetch
 * functions for the API operations the orchestrator drives:
 *
 * - `POST   /sign_ins`           — `createSignIn`
 * - `POST   /sign_ins/{attempt_id}/verify` — `verifySignIn`
 * - `POST   /sign_ups`           — `createSignUp`
 * - `POST   /sessions/exchange` — `exchangeHandoff`
 * - `GET    /sessions/me`       — `getMySession`
 * - `GET    /sessions/me/csrf`  — `getMySessionCsrfToken`
 * - `DELETE /sessions/me`       — `revokeMySession`
 *
 * The platform (Zitadel's console signs in to it) is not a project path: a
 * project handle marked `platform` calls the platform's own operations,
 * `/platform/sign_ins/...` and `/platform/sessions/...`
 * (`createPlatformSignIn`, `getMyPlatformSession`, …), which name no project.
 *
 * The wrappers exist for one reason: every API call must run with
 * `credentials: "include"` so the HttpOnly cookies of the sign-in and of the
 * session round-trip. Centralising that here keeps every call site
 * honest.
 *
 * Each operation is imported on its own and called with the element's
 * {@link ZitadelClient}, so a bundle carries these and none of the rest,
 * and nothing another client on the page sets reaches the element's requests.
 */
import {
  createPlatformSignIn,
  createPlatformSignUp,
  createSignIn,
  createSignUp,
  exchangeHandoff,
  exchangePlatformHandoff,
  getMyPlatformSession,
  getMyPlatformSessionCsrfToken,
  getMySession,
  getMySessionCsrfToken,
  revokeMyPlatformSession,
  revokeMySession,
  verifyPlatformSignIn,
  verifySignIn,
} from "@zitadel/api/generated/endpoints/zitadelNextGen";
import type {
  CreateSignIn200,
  CreateSignInBody,
  CreateSignUpBody,
  ExchangeHandoff200,
  ExchangeHandoffBody,
  GetMySession200,
  VerifySignInBody,
} from "@zitadel/api/generated/model";
import {
  AuthUnauthorizedError,
  SessNotFoundError,
  SessProjectMismatchError,
} from "@zitadel/api/generated/errors";
import type { ZitadelClient } from "@zitadel/api/runtime/client";

/** The header the session-bound CSRF token travels in (ADR 053 §5). */
const CSRF_HEADER = "X-Zitadel-CSRF";

const apiRequestInit: RequestInit = { credentials: "include" };

/**
 * A session read is never answered from the browser's cache: it decides who is shown as signed in.
 */
const sessionReadInit: RequestInit = { ...apiRequestInit, cache: "no-store" };

/**
 * The signed-in session as the orchestrator renders it. `GET .../sessions/me`
 * hydrates the user's conventional identity attributes, so the generated
 * schema carries optional `name` and `email` alongside `user_id`; both stay
 * absent for anonymous sessions and schemas without those properties.
 */
export type SessionIdentity = GetMySession200;

/**
 * The project a session call is for, and whether it is the platform (the
 * `ZitadelProject` handle's `platform`).
 */
export type SessionProject = Readonly<{ projectId: string; platform?: boolean }>;

/**
 * The project's id when `project` is a project's, or `undefined` for the
 * platform, whose operations are its own and name no project.
 */
function projectIdOf(project: SessionProject): string | undefined {
  return project.platform ? undefined : project.projectId;
}

/**
 * The three calls a login is made of, bound to one project. All three answer
 * the same: what the person can do next.
 */
export interface SignInCalls {
  /** Starts a sign-in. */
  signIn(body: CreateSignInBody): Promise<CreateSignIn200>;
  /** Takes a sign-in further, or says where it stands when `body` is empty. */
  verify(attemptId: string, body: VerifySignInBody): Promise<CreateSignIn200>;
  /** Says what a sign-up page has to show, or creates the account. */
  signUp(body: CreateSignUpBody): Promise<CreateSignIn200>;
}

/**
 * Binds the sign-in calls to a client and a project.
 *
 * @param client - The API client to send the calls with.
 * @param project - The project to sign in to, or the platform.
 * @returns The calls.
 */
export function signInCalls(client: ZitadelClient, project: SessionProject): SignInCalls {
  const id = projectIdOf(project);
  if (id === undefined) {
    return {
      signIn: (body) => createPlatformSignIn(client, body, apiRequestInit),
      verify: (attemptId, body) => verifyPlatformSignIn(client, attemptId, body, apiRequestInit),
      signUp: (body) => createPlatformSignUp(client, body, apiRequestInit),
    };
  }
  return {
    signIn: (body) => createSignIn(client, id, body, apiRequestInit),
    verify: (attemptId, body) => verifySignIn(client, id, attemptId, body, apiRequestInit),
    signUp: (body) => createSignUp(client, id, body, apiRequestInit),
  };
}

/**
 * Exchange a finished sign-in's `handoff_token` for an authenticated session of
 * the project. The server sets the HttpOnly session cookie on success.
 */
export async function exchangeSession(
  client: ZitadelClient,
  project: SessionProject,
  body: ExchangeHandoffBody,
): Promise<ExchangeHandoff200> {
  const projectId = projectIdOf(project);
  return projectId === undefined
    ? exchangePlatformHandoff(client, body, apiRequestInit)
    : exchangeHandoff(client, projectId, body, apiRequestInit);
}

/**
 * Reads the current session (`GET /projects/{project_id}/sessions/me`) with
 * credentials so the session cookie authenticates the request. Used by the
 * orchestrator's signed-in surfaces to render the user's identity.
 *
 * A session of another project on the same server, which the server refuses
 * (`403 sess.project_mismatch`), resolves to `null`: it is live, but not this
 * app's. Without a project there is no session to read. Any other failure
 * rejects.
 *
 * @param client - The API client to send the read with.
 * @param project - The project whose session to read.
 * @returns The session, or `null` when it belongs to another project or there
 *   is no project.
 * @throws When the read fails for any other reason, such as an `ApiError` for an HTTP error
 *   answer.
 */
export async function getSession(
  client: ZitadelClient,
  project: SessionProject,
): Promise<SessionIdentity | null> {
  const { projectId } = project;
  if (!projectId) {
    return null;
  }
  try {
    // The platform's session is read on its own path, and still names the
    // platform's id, which the handle carries: the same check holds for both.
    const id = projectIdOf(project);
    const session =
      id === undefined
        ? await getMyPlatformSession(client, sessionReadInit)
        : await getMySession(client, id, sessionReadInit);
    return session.project_id === projectId ? session : null;
  } catch (error) {
    if (error instanceof SessProjectMismatchError) {
      return null;
    }
    throw error;
  }
}

/**
 * Revokes the current session (`DELETE /projects/{project_id}/sessions/me`)
 * with credentials. The
 * server deletes the session and clears the cookie via `Set-Cookie: Max-Age=0`.
 * Sign-out is a write, so it carries the session's CSRF token (ADR 053 §5),
 * read first from `GET .../sessions/me/csrf` and sent on this one request only:
 * the element shares the page with the host app's own API client.
 *
 * Both calls name the element's project. Two refusals leave nothing of this
 * app's to revoke, so the call resolves: a session that is already gone, signed
 * out in another tab or expired (`401 auth.unauthorized`, or `404 sess.not_found` when it ended
 * between the two requests), and a session of
 * another project on the same server (`403 sess.project_mismatch`), which stays
 * live and keeps its cookie. Any other failure rejects.
 *
 * @param client - The API client to send the calls with.
 * @param project - The project whose session to revoke.
 * @returns `true` once this call revoked a session, `false` when there was
 *   none to revoke or the cookie holds another project's session, which stays.
 * @throws When the revoke fails for any other reason, such as an `ApiError` for an HTTP error
 *   answer.
 */
export async function revokeSession(
  client: ZitadelClient,
  project: SessionProject,
): Promise<boolean> {
  const { projectId } = project;
  if (!projectId) {
    return false;
  }
  try {
    const id = projectIdOf(project);
    const { csrf_token } =
      id === undefined
        ? await getMyPlatformSessionCsrfToken(client, apiRequestInit)
        : await getMySessionCsrfToken(client, id, apiRequestInit);
    const init = { ...apiRequestInit, headers: { [CSRF_HEADER]: csrf_token } };
    await (id === undefined
      ? revokeMyPlatformSession(client, init)
      : revokeMySession(client, id, init));
    return true;
  } catch (error) {
    if (
      error instanceof AuthUnauthorizedError ||
      error instanceof SessNotFoundError ||
      error instanceof SessProjectMismatchError
    ) {
      return false;
    }
    throw error;
  }
}
