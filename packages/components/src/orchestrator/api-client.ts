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
 * The wrappers exist for one reason: every API call must run with
 * `credentials: "include"` so the stateless `_zflow_{flow_id}` and session
 * HttpOnly cookies round-trip. Centralising that here keeps every call site
 * honest.
 *
 * Each operation is imported on its own and called with the element's
 * {@link ZitadelClient}, so a bundle carries these seven and none of the rest,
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
  ExchangeHandoffParams,
  GetMySession200,
  SubmitFlowStepBody,
} from "@zitadel/api/generated/model";
import { AuthUnauthorizedError, SessProjectMismatchError } from "@zitadel/api/generated/errors";
import type { ZitadelClient } from "@zitadel/api/runtime/client";
import { HttpBadRequestError } from "@zitadel/api/runtime/fetch";

/** The header the session-bound CSRF token travels in (ADR 053 §5). */
const CSRF_HEADER = "X-Zitadel-CSRF";

const apiRequestInit: RequestInit = { credentials: "include" };

/**
 * The signed-in session as the orchestrator renders it. `GET /sessions/me`
 * hydrates the user's conventional identity attributes, so the generated
 * schema carries optional `name` and `email` alongside `user_id`; both stay
 * absent for anonymous sessions and schemas without those properties.
 */
export type SessionIdentity = GetMySession200;

export async function startFlow(
  client: ZitadelClient,
  input: CreateFlowBody,
): Promise<CreateFlow201> {
  return createFlow(client, input, apiRequestInit);
}

// Field validation errors come back as 400 with the step echoed and
// `step.error` set. Unwrap that shape so it flows through like a 200;
// everything else bubbles.
export async function submitStep(
  client: ZitadelClient,
  id: string,
  body: SubmitFlowStepBody,
): Promise<CreateFlow201> {
  try {
    return await submitFlowStep(client, id, body, apiRequestInit);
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

export async function getCurrentStep(client: ZitadelClient, id: string): Promise<CreateFlow201> {
  return getFlowStep(client, id, apiRequestInit);
}

/**
 * Exchange a terminal-flow `handoff_token` for an authenticated session.
 * The server sets the HttpOnly session cookie on success.
 *
 * Uses the generated `exchangeHandoff`, which handles the
 * `project_id` query parameter via {@link ExchangeHandoffParams}.
 */
export async function exchangeSession(
  client: ZitadelClient,
  body: ExchangeHandoffBody,
  params: ExchangeHandoffParams,
): Promise<ExchangeHandoff200> {
  return exchangeHandoff(client, body, params, apiRequestInit);
}

/**
 * Reads the current session (`GET /sessions/me`) with credentials so the
 * session cookie authenticates the request. Used by the
 * orchestrator's signed-in surfaces to render the user's identity.
 *
 * The read names the element's project. A session of another project on the
 * same server, which the server refuses (`403 sess.project_mismatch`) or a
 * server that predates the parameter answers for, resolves to `null`: it is
 * live, but not this app's. Any other failure rejects.
 *
 * @param client - The API client to send the read with.
 * @param projectId - The project whose session to read; empty reads any.
 * @returns The session, or `null` when it belongs to another project.
 * @throws When the read fails for any other reason, such as an `ApiError` for an HTTP error
 *   answer.
 */
export async function getSession(
  client: ZitadelClient,
  projectId: string,
): Promise<SessionIdentity | null> {
  if (!projectId) {
    return getMySession(client, undefined, apiRequestInit);
  }
  try {
    const session = await getMySession(client, { project_id: projectId }, apiRequestInit);
    return session.project_id === projectId ? session : null;
  } catch (error) {
    if (error instanceof SessProjectMismatchError) {
      return null;
    }
    throw error;
  }
}

/**
 * Revokes the current session (`DELETE /sessions/me`) with credentials. The
 * server deletes the session and clears the cookie via `Set-Cookie: Max-Age=0`.
 * Sign-out is a write, so it carries the session's CSRF token (ADR 053 §5),
 * read first from `GET /sessions/me/csrf` and sent on this one request only:
 * the element shares the page with the host app's own API client.
 *
 * Both calls name the element's project. Two refusals leave nothing of this
 * app's to revoke, so the call resolves: a session that is already gone, signed
 * out in another tab or expired (`401 auth.unauthorized`), and a session of
 * another project on the same server (`403 sess.project_mismatch`), which stays
 * live and keeps its cookie. Any other failure rejects.
 *
 * @param client - The API client to send the calls with.
 * @param projectId - The project whose session to revoke.
 * @returns `true` once this call revoked a session, `false` when there was
 *   none to revoke or the cookie holds another project's session, which stays.
 * @throws When the revoke fails for any other reason, such as an `ApiError` for an HTTP error
 *   answer.
 */
export async function revokeSession(client: ZitadelClient, projectId: string): Promise<boolean> {
  const params = projectId ? { project_id: projectId } : undefined;
  try {
    const { csrf_token } = await getMySessionCsrfToken(client, params, apiRequestInit);
    await revokeMySession(client, params, {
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
