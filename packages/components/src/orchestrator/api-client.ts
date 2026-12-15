/**
 * Thin wrappers around the orval-generated `@zitadel/api` fetch
 * functions for the API operations the orchestrator drives:
 *
 * - `POST   /flows`              — `createFlow`
 * - `POST   /flows/{flow_id}/submit`  — `submitFlowStep`
 * - `GET    /flows/{flow_id}`         — `getFlowStep`
 * - `POST   /sessions/exchange` — `exchangeHandoff`
 * - `GET    /sessions/me`       — `getMySession`
 * - `GET    /sessions/me/csrf`  — `getMySessionCsrfToken`
 * - `DELETE /sessions/me`       — `revokeMySession`
 *
 * The platform (Zitadel's console signs in to it) is not a project path: a
 * project handle marked `platform` calls the same operations with
 * `PLATFORM_PROJECT_ID`, and the client sends them to the platform's own path,
 * `/platform/flows/...` and `/platform/sessions/...`.
 *
 * The wrappers exist for one reason: every API call must run with
 * `credentials: "include"` so the stateless `_zflow_{flow_id}` and session
 * HttpOnly cookies round-trip. Centralising that here keeps every call site
 * honest.
 *
 * Each operation is imported on its own and called with the element's
 * {@link ZitadelClient}, so a bundle carries these and none of the rest,
 * and nothing another client on the page sets reaches the element's requests.
 *
 * Types come straight from `@zitadel/api/generated/model`. Orval
 * emits per-operation aliases (`CreateFlow201`, `GetFlowStep200`,
 * `SubmitFlowStep200`) for what is structurally the same response; the
 * orchestrator stores them as `CreateFlow201` because that is the alias
 * orval gives the start-of-flow response.
 */
import {
  createFlow,
  exchangeHandoff,
  getFlowStep,
  getMySession,
  getMySessionCsrfToken,
  revokeMySession,
  submitFlowStep,
} from "@zitadel/api/generated/endpoints/zitadelNextGen";
import type {
  CreateFlow201,
  CreateFlowBody,
  ExchangeHandoff200,
  ExchangeHandoffBody,
  GetMySession200,
  SubmitFlowStepBody,
} from "@zitadel/api/generated/model";
import { AuthUnauthorizedError, SessProjectMismatchError } from "@zitadel/api/generated/errors";
import type { ZitadelClient } from "@zitadel/api/runtime/client";
import { PLATFORM_PROJECT_ID } from "@zitadel/api/runtime/platform";
import { HttpBadRequestError } from "@zitadel/api/runtime/fetch";

/** The header the session-bound CSRF token travels in (ADR 053 §5). */
const CSRF_HEADER = "X-Zitadel-CSRF";

const apiRequestInit: RequestInit = { credentials: "include" };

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

/** A flow call's project: a project's id, or the handle that may say it is the platform. */
export type FlowProject = string | SessionProject;

/**
 * The id the API addresses `project` by: the platform's own id for the
 * platform, whose calls the client sends to `/platform`.
 */
function addressedId(project: FlowProject): string {
  if (typeof project === "string") {
    return project;
  }
  return project.platform ? PLATFORM_PROJECT_ID : project.projectId;
}

export async function startFlow(
  client: ZitadelClient,
  project: FlowProject,
  input: CreateFlowBody,
): Promise<CreateFlow201> {
  return createFlow(client, addressedId(project), input, apiRequestInit);
}

// Field validation errors come back as 400 with the step echoed and
// `step.error` set. Unwrap that shape so it flows through like a 200;
// everything else bubbles.
export async function submitStep(
  client: ZitadelClient,
  project: FlowProject,
  id: string,
  body: SubmitFlowStepBody,
): Promise<CreateFlow201> {
  try {
    return await submitFlowStep(client, addressedId(project), id, body, apiRequestInit);
  } catch (error) {
    if (error instanceof HttpBadRequestError && isFlowResponse(error.body)) {
      return error.body;
    }
    throw error;
  }
}

function isFlowResponse(body: unknown): body is CreateFlow201 {
  return typeof body === "object" && body !== null && "step" in body;
}

export async function getCurrentStep(
  client: ZitadelClient,
  project: FlowProject,
  id: string,
): Promise<CreateFlow201> {
  return getFlowStep(client, addressedId(project), id, apiRequestInit);
}

/**
 * Exchange a terminal-flow `handoff_token` for an authenticated session of
 * the project. The server sets the HttpOnly session cookie on success.
 */
export async function exchangeSession(
  client: ZitadelClient,
  project: SessionProject,
  body: ExchangeHandoffBody,
): Promise<ExchangeHandoff200> {
  return exchangeHandoff(client, addressedId(project), body, apiRequestInit);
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
    const id = addressedId(project);
    const session = await getMySession(client, id, apiRequestInit);
    return session.project_id === id ? session : null;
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
 * out in another tab or expired (`401 auth.unauthorized`), and a session of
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
    const id = addressedId(project);
    const { csrf_token } = await getMySessionCsrfToken(client, id, apiRequestInit);
    await revokeMySession(client, id, {
      ...apiRequestInit,
      headers: { [CSRF_HEADER]: csrf_token },
    });
    return true;
  } catch (error) {
    if (error instanceof AuthUnauthorizedError || error instanceof SessProjectMismatchError) {
      return false;
    }
    throw error;
  }
}
