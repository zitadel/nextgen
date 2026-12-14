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
 * - `GET    /users/me`          — `getMyUser`
 * - `PATCH  /users/me`          — `updateMyUser`
 * - `GET    /users/me/schema`   — `getMyUserSchema`
 * - `GET    /users/me/sessions` — `listMySessions`
 * - `DELETE /sessions/{id}`     — `revokeSession`
 * - `GET    /users/me/password` — `getMyPasswordState`
 * - `PUT    /users/me/password` — `updateMyPassword`
 * - `GET    /users/me/identity_links` — `listMyIdentityLinks`
 * - `DELETE /users/me/identity_links/{id}` — `deleteMyIdentityLink`
 * - `DELETE /users/me` — `deleteMyUser`
 * - `GET    /users/me/passkeys` — `listMyPasskeys`
 * - `POST   /users/me/passkeys/registrations` — `createMyPasskeyRegistration`
 * - `POST   /users/me/passkeys/registrations/{id}` — `completeMyPasskeyRegistration`
 * - `PATCH  /users/me/passkeys/{id}` — `updateMyPasskey`
 * - `DELETE /users/me/passkeys/{id}` — `deleteMyPasskey`
 * - `GET    /users/me/consents`      — `listMyConsents`
 * - `DELETE /users/me/consents`      — `revokeMyConsents`
 * - `DELETE /users/me/consents/{id}` — `revokeMyConsent`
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
  completeMyPasskeyRegistration,
  createFlow,
  createMyPasskeyRegistration,
  deleteMyIdentityLink,
  deleteMyPasskey,
  deleteMyUser,
  exchangeHandoff,
  getFlowStep,
  getMyPasswordState,
  getMySession,
  getMySessionCsrfToken,
  getMyUser,
  getMyUserSchema,
  listMyConsents,
  listMyIdentityLinks,
  listMyPasskeys,
  listMySessions,
  revokeMyConsent,
  revokeMyConsents,
  revokeMySession,
  revokeSession as revokeSessionById,
  submitFlowStep,
  updateMyPassword,
  updateMyPasskey,
  updateMyUser,
} from "@zitadel/api/generated/endpoints/zitadelNextGen";
import type {
  CompleteMyPasskeyRegistrationBody,
  CreateMyPasskeyRegistration201,
  ListMyPasskeys200PasskeysItem,
  CreateFlow201,
  CreateFlowBody,
  ExchangeHandoff200,
  ExchangeHandoffBody,
  ExchangeHandoffParams,
  GetMyPasswordState200,
  GetMySession200,
  GetMyUser200,
  GetMyUserSchema200,
  ListMyConsents200ConsentsItem,
  ListMyIdentityLinks200IdentityLinksItem,
  ListMySessions200SessionsItem,
  SubmitFlowStepBody,
  UpdateMyPasswordBody,
  UpdateMyUserBodyAttributes,
} from "@zitadel/api/generated/model";
import {
  AuthUnauthorizedError,
  ConsentNotFoundError,
  SessNotFoundError,
  SessProjectMismatchError,
  UserIdentityLinkNotFoundError,
  UserPasskeyNotFoundError,
} from "@zitadel/api/generated/errors";
import type { ZitadelClient } from "@zitadel/api/runtime/client";
import { HttpBadRequestError } from "@zitadel/api/runtime/fetch";

/** The header the session-bound CSRF token travels in (ADR 053 §5). */
const CSRF_HEADER = "X-Zitadel-CSRF";

/**
 * What every request of an element is sent with: the session cookie travels with it.
 */
export const apiRequestInit: RequestInit = { credentials: "include" };

/**
 * The signed-in session as the orchestrator renders it. `GET /sessions/me`
 * hydrates the user's conventional identity attributes, so the generated
 * schema carries optional `name` and `email` alongside `user_id`; both stay
 * absent for anonymous sessions and schemas without those properties.
 */
export type SessionIdentity = GetMySession200;

/**
 * Starts a login flow on the server.
 *
 * @param client - The client that calls the API.
 * @param input - The body of the request that creates the flow.
 * @returns The first step of the flow.
 */
export async function startFlow(
  client: ZitadelClient,
  input: CreateFlowBody,
): Promise<CreateFlow201> {
  return createFlow(client, input, apiRequestInit);
}

// Field validation errors come back as 400 with the step echoed and
// `step.error` set. Unwrap that shape so it flows through like a 200;
// everything else bubbles.
/**
 * Submits the answers of a step of a flow.
 *
 * @param client - The client that calls the API.
 * @param id - The ID of the flow.
 * @param body - The answers of the step.
 * @returns The next step, including a step that refuses the answers with its errors.
 */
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

/**
 * Reads the step a flow is on now.
 *
 * @param client - The client that calls the API.
 * @param id - The ID of the flow.
 * @returns The current step.
 */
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
 * Builds the options of one state-changing request on the signed-in session: credentials, and the
 * session's CSRF token (ADR 053 §5) read first from `GET /sessions/me/csrf`. The token goes on
 * this one request only, because the element shares the page with the host app's own API client.
 *
 * @param client - The element's API client.
 * @param projectId - The element's project, or an empty string when it names none.
 * @returns The `RequestInit` to pass to the write.
 * @throws ApiError when the server refuses to hand out a token, such as without a session.
 */
export async function csrfRequestInit(
  client: ZitadelClient,
  projectId: string,
): Promise<RequestInit> {
  const params = projectId ? { project_id: projectId } : undefined;
  const { csrf_token } = await getMySessionCsrfToken(client, params, apiRequestInit);
  return {
    ...apiRequestInit,
    headers: { [CSRF_HEADER]: csrf_token },
  };
}

/**
 * Revokes the current session (`DELETE /sessions/me`) with credentials. The
 * server deletes the session and clears the cookie via `Set-Cookie: Max-Age=0`.
 * Sign-out is a write, so it carries the session's CSRF token ({@link csrfRequestInit}).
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
    await revokeMySession(client, params, await csrfRequestInit(client, projectId));
    return true;
  } catch (error) {
    if (error instanceof AuthUnauthorizedError || error instanceof SessProjectMismatchError) {
      return false;
    }
    throw error;
  }
}

/**
 * The query that holds a request on the signed-in user to the element's project.
 *
 * @param projectId - The element's project, or an empty string when it names none.
 * @returns The parameters, or `undefined` when there is no project to name.
 */
function projectParams(projectId: string): { project_id: string } | undefined {
  return projectId ? { project_id: projectId } : undefined;
}

/**
 * Reads the signed-in user (`GET /users/me`).
 *
 * @param client - The element's API client.
 * @param projectId - The element's project, or an empty string when it names none.
 * @param init - The options the request is sent with.
 * @returns The user.
 * @throws ApiError when the server refuses the read.
 */
export async function readMyUser(
  client: ZitadelClient,
  projectId: string,
  init: RequestInit,
): Promise<GetMyUser200> {
  return getMyUser(client, projectParams(projectId), init);
}

/**
 * Reads the schema of the signed-in user's record (`GET /users/me/schema`).
 *
 * @param client - The element's API client.
 * @param projectId - The element's project, or an empty string when it names none.
 * @param init - The options the request is sent with.
 * @returns The schema resource.
 * @throws ApiError when the server refuses the read.
 */
export async function readMyUserSchema(
  client: ZitadelClient,
  projectId: string,
  init: RequestInit,
): Promise<GetMyUserSchema200> {
  return getMyUserSchema(client, projectParams(projectId), init);
}

/**
 * Merges changes into the signed-in user's attributes (`PATCH /users/me`).
 *
 * @param client - The element's API client.
 * @param projectId - The element's project, or an empty string when it names none.
 * @param attributes - The changed attributes only; `null` deletes one.
 * @param init - The options the request is sent with, including the CSRF header.
 * @returns The updated user.
 * @throws ApiError when the server refuses the change, such as a value the schema does not allow.
 */
export async function patchMyUser(
  client: ZitadelClient,
  projectId: string,
  attributes: UpdateMyUserBodyAttributes,
  init: RequestInit,
): Promise<GetMyUser200> {
  return updateMyUser(client, { attributes }, projectParams(projectId), init);
}

/**
 * Follows a list's `next_page_token` until the last page.
 *
 * @typeParam Item - One entry of the list.
 * @param read - Reads the page a token names, or the first page without one.
 * @returns Every entry, in the order the server lists them.
 * @throws Whatever a read rejects with.
 */
async function readAllPages<Item>(
  read: (pageToken: string | undefined) => Promise<{
    items: readonly Item[];
    next: string | null | undefined;
  }>,
): Promise<Item[]> {
  const items: Item[] = [];
  let pageToken: string | undefined;
  do {
    const page = await read(pageToken);
    items.push(...page.items);
    pageToken = page.next ?? undefined;
  } while (pageToken);
  return items;
}

/**
 * Reads every session of the signed-in user (`GET /users/me/sessions`), newest first.
 *
 * @param client - The element's API client.
 * @param projectId - The element's project, or an empty string when it names none.
 * @param init - The options each request is sent with.
 * @returns The sessions, expired ones included.
 * @throws ApiError when the server refuses a read.
 */
export async function listSessions(
  client: ZitadelClient,
  projectId: string,
  init: RequestInit,
): Promise<ListMySessions200SessionsItem[]> {
  return readAllPages(async (pageToken) => {
    const params = { ...projectParams(projectId), page_token: pageToken };
    const page = await listMySessions(client, params, init);
    return { items: page.sessions, next: page.next_page_token };
  });
}

/**
 * Ends another session of the signed-in user (`DELETE /sessions/{session_id}`). The current one
 * is ended with {@link revokeSession}, which also clears the cookie.
 *
 * A session that is already gone resolves: the server answers `404 sess.not_found`, which must
 * not be read as the end of the session making the request.
 *
 * The request goes without the project's publishable key: the operation also takes a bearer, and
 * the server then judges the key instead of the session cookie and refuses it.
 *
 * @param client - The element's API client.
 * @param sessionId - The session to end.
 * @param init - The options the request is sent with, including the CSRF header.
 * @throws ApiError when the server refuses for any other reason.
 */
export async function revokeOtherSession(
  client: ZitadelClient,
  sessionId: string,
  init: RequestInit,
): Promise<void> {
  try {
    await revokeSessionById(client.with({ token: undefined }), sessionId, init);
  } catch (error) {
    if (!(error instanceof SessNotFoundError)) {
      throw error;
    }
  }
}

/**
 * Reads whether the signed-in user has a password (`GET /users/me/password`).
 *
 * @param client - The element's API client.
 * @param projectId - The element's project, or an empty string when it names none.
 * @param init - The options the request is sent with.
 * @returns The state; `set_at` is absent when the user has no password.
 * @throws ApiError when the server refuses the read.
 */
export async function readMyPasswordState(
  client: ZitadelClient,
  projectId: string,
  init: RequestInit,
): Promise<GetMyPasswordState200> {
  return getMyPasswordState(client, projectParams(projectId), init);
}

/**
 * Replaces the signed-in user's password (`PUT /users/me/password`).
 *
 * @param client - The element's API client.
 * @param projectId - The element's project, or an empty string when it names none.
 * @param passwords - The current password and the new one.
 * @param init - The options the request is sent with, including the CSRF header.
 * @throws ApiError when the current password is wrong or the new one breaks the password policy.
 */
export async function changeMyPassword(
  client: ZitadelClient,
  projectId: string,
  passwords: UpdateMyPasswordBody,
  init: RequestInit,
): Promise<void> {
  await updateMyPassword(client, passwords, projectParams(projectId), init);
}

/**
 * Reads every provider account linked to the signed-in user (`GET /users/me/identity_links`),
 * oldest first.
 *
 * @param client - The element's API client.
 * @param projectId - The element's project, or an empty string when it names none.
 * @param init - The options each request is sent with.
 * @returns The links.
 * @throws ApiError when the server refuses a read.
 */
export async function listIdentityLinks(
  client: ZitadelClient,
  projectId: string,
  init: RequestInit,
): Promise<ListMyIdentityLinks200IdentityLinksItem[]> {
  return readAllPages(async (pageToken) => {
    const params = { ...projectParams(projectId), page_token: pageToken };
    const page = await listMyIdentityLinks(client, params, init);
    return { items: page.identity_links, next: page.next_page_token };
  });
}

/**
 * Removes one provider account from the signed-in user
 * (`DELETE /users/me/identity_links/{link_id}`). A link that is already gone resolves.
 *
 * @param client - The element's API client.
 * @param projectId - The element's project, or an empty string when it names none.
 * @param linkId - The link to remove.
 * @param init - The options the request is sent with, including the CSRF header.
 * @throws ApiError when the server refuses, such as for the user's only way to sign in.
 */
export async function unlinkIdentity(
  client: ZitadelClient,
  projectId: string,
  linkId: string,
  init: RequestInit,
): Promise<void> {
  try {
    await deleteMyIdentityLink(client, linkId, projectParams(projectId), init);
  } catch (error) {
    if (!(error instanceof UserIdentityLinkNotFoundError)) {
      throw error;
    }
  }
}

/**
 * Reads every consent the signed-in user gave an app (`GET /users/me/consents`), the last
 * answered first.
 *
 * @param client - The element's API client.
 * @param projectId - The element's project, or an empty string when it names none.
 * @param init - The options each request is sent with.
 * @returns The consents.
 * @throws ApiError when the server refuses a read.
 */
export async function listConsents(
  client: ZitadelClient,
  projectId: string,
  init: RequestInit,
): Promise<ListMyConsents200ConsentsItem[]> {
  return readAllPages(async (pageToken) => {
    const params = { ...projectParams(projectId), page_token: pageToken };
    const page = await listMyConsents(client, params, init);
    return { items: page.consents, next: page.next_page_token };
  });
}

/**
 * Revokes one consent and ends its app's refresh tokens
 * (`DELETE /users/me/consents/{consent_id}`). A consent that is already gone resolves.
 *
 * @param client - The element's API client.
 * @param projectId - The element's project, or an empty string when it names none.
 * @param consentId - The consent to revoke.
 * @param init - The options the request is sent with, including the CSRF header.
 * @throws ApiError when the server refuses for any other reason.
 */
export async function revokeConsent(
  client: ZitadelClient,
  projectId: string,
  consentId: string,
  init: RequestInit,
): Promise<void> {
  try {
    await revokeMyConsent(client, consentId, projectParams(projectId), init);
  } catch (error) {
    if (!(error instanceof ConsentNotFoundError)) {
      throw error;
    }
  }
}

/**
 * Disconnects every app at once: revokes all consents and ends every refresh token any client
 * holds for the user (`DELETE /users/me/consents`).
 *
 * @param client - The element's API client.
 * @param projectId - The element's project, or an empty string when it names none.
 * @param init - The options the request is sent with, including the CSRF header.
 * @throws ApiError when the server refuses.
 */
export async function revokeAllConsents(
  client: ZitadelClient,
  projectId: string,
  init: RequestInit,
): Promise<void> {
  await revokeMyConsents(client, projectParams(projectId), init);
}

/**
 * Reads every passkey of the signed-in user (`GET /users/me/passkeys`), newest first.
 *
 * @param client - The element's API client.
 * @param projectId - The element's project, or an empty string when it names none.
 * @param init - The options each request is sent with.
 * @returns The passkeys.
 * @throws ApiError when the server refuses a read.
 */
export async function listPasskeys(
  client: ZitadelClient,
  projectId: string,
  init: RequestInit,
): Promise<ListMyPasskeys200PasskeysItem[]> {
  return readAllPages(async (pageToken) => {
    const params = { ...projectParams(projectId), page_token: pageToken };
    const page = await listMyPasskeys(client, params, init);
    return { items: page.passkeys, next: page.next_page_token };
  });
}

/**
 * Starts a passkey registration for the signed-in user (`POST /users/me/passkeys/registrations`).
 * The browser's `Origin` header names the relying party.
 *
 * @param client - The element's API client.
 * @param projectId - The element's project, or an empty string when it names none.
 * @param init - The options the request is sent with, including the CSRF header.
 * @returns The registration's id and the options for `navigator.credentials.create()`.
 * @throws ApiError when the server refuses, such as when the sign-in is not recent.
 */
export async function createPasskeyRegistration(
  client: ZitadelClient,
  projectId: string,
  init: RequestInit,
): Promise<CreateMyPasskeyRegistration201> {
  return createMyPasskeyRegistration(client, projectParams(projectId), init);
}

/**
 * Finishes a passkey registration with the browser's answer
 * (`POST /users/me/passkeys/registrations/{registration_id}`).
 *
 * @param client - The element's API client.
 * @param projectId - The element's project, or an empty string when it names none.
 * @param registrationId - The id that {@link createPasskeyRegistration} returned.
 * @param body - The serialized credential.
 * @param init - The options the request is sent with, including the CSRF header.
 * @throws ApiError when the server refuses the credential.
 */
export async function completePasskeyRegistration(
  client: ZitadelClient,
  projectId: string,
  registrationId: string,
  body: CompleteMyPasskeyRegistrationBody,
  init: RequestInit,
): Promise<void> {
  await completeMyPasskeyRegistration(client, registrationId, body, projectParams(projectId), init);
}

/**
 * Renames one passkey of the signed-in user (`PATCH /users/me/passkeys/{passkey_id}`).
 *
 * @param client - The element's API client.
 * @param projectId - The element's project, or an empty string when it names none.
 * @param passkeyId - The passkey to rename.
 * @param name - The new name, at most 64 characters.
 * @param init - The options the request is sent with, including the CSRF header.
 * @throws ApiError when the server refuses, such as for a name it does not accept.
 */
export async function renamePasskey(
  client: ZitadelClient,
  projectId: string,
  passkeyId: string,
  name: string,
  init: RequestInit,
): Promise<void> {
  await updateMyPasskey(client, passkeyId, { name }, projectParams(projectId), init);
}

/**
 * Removes one passkey of the signed-in user (`DELETE /users/me/passkeys/{passkey_id}`). A passkey
 * that is already gone resolves.
 *
 * @param client - The element's API client.
 * @param projectId - The element's project, or an empty string when it names none.
 * @param passkeyId - The passkey to remove.
 * @param init - The options the request is sent with, including the CSRF header.
 * @throws ApiError when the server refuses, such as for the user's only way to sign in.
 */
export async function deletePasskey(
  client: ZitadelClient,
  projectId: string,
  passkeyId: string,
  init: RequestInit,
): Promise<void> {
  try {
    await deleteMyPasskey(client, passkeyId, projectParams(projectId), init);
  } catch (error) {
    if (!(error instanceof UserPasskeyNotFoundError)) {
      throw error;
    }
  }
}

/**
 * Deletes the signed-in user's account (`DELETE /users/me`). The server clears the session cookie.
 *
 * @param client - The element's API client.
 * @param projectId - The element's project, or an empty string when it names none.
 * @param init - The options the request is sent with, including the CSRF header.
 * @throws ApiError when the server refuses, such as for the only owner of a project.
 */
export async function deleteAccount(
  client: ZitadelClient,
  projectId: string,
  init: RequestInit,
): Promise<void> {
  await deleteMyUser(client, projectParams(projectId), init);
}
