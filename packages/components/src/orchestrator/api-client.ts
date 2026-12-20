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
 * project handle marked `platform` calls the platform's own operations,
 * `/platform/flows/...` and `/platform/sessions/...` (`createPlatformFlow`,
 * `getMyPlatformSession`, …), which name no project.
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
  createPlatformFlow,
  deleteMyIdentityLink,
  deleteMyPasskey,
  deleteMyUser,
  exchangeHandoff,
  exchangePlatformHandoff,
  getFlowStep,
  getMyPasswordState,
  getMyPlatformSession,
  getMyPlatformSessionCsrfToken,
  getMySession,
  getMySessionCsrfToken,
  getMyUser,
  getMyUserSchema,
  getPlatformFlowStep,
  listMyConsents,
  listMyPersonalAccessTokens,
  createMyPersonalAccessToken,
  revokeMyPersonalAccessToken,
  listMyTeams,
  listMyIdentityLinks,
  listMyPasskeys,
  listMySessions,
  revokeMyConsent,
  revokeMyConsents,
  revokeMyPlatformSession,
  revokeMySession,
  revokeSession as revokeSessionById,
  submitFlowStep,
  submitPlatformFlowStep,
  updateMyPassword,
  updateMyPasskey,
  updateMyUser,
} from "@zitadel/api/generated/endpoints/zitadelNextGen";
import type {
  CreateMyPersonalAccessToken201,
  CreateMyPersonalAccessTokenBody,
  ListMyPersonalAccessTokens200PersonalAccessTokensItem,
  ListMyTeams200TeamsItem,
  CompleteMyPasskeyRegistrationBody,
  CreateFlow201,
  CreateFlowBody,
  CreateMyPasskeyRegistration201,
  ExchangeHandoff200,
  ExchangeHandoffBody,
  GetMyPasswordState200,
  GetMySession200,
  GetMyUser200,
  GetMyUserSchema200,
  ListMyConsents200ConsentsItem,
  ListMyIdentityLinks200IdentityLinksItem,
  ListMyPasskeys200PasskeysItem,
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

/** A flow call's project: a project's id, or the handle that may say it is the platform. */
export type FlowProject = string | SessionProject;

/**
 * The project's id when `project` is a project's, or `undefined` for the
 * platform, whose operations are its own and name no project.
 */
function projectIdOf(project: FlowProject): string | undefined {
  if (typeof project === "string") {
    return project;
  }
  return project.platform ? undefined : project.projectId;
}

export async function startFlow(
  client: ZitadelClient,
  project: FlowProject,
  input: CreateFlowBody,
): Promise<CreateFlow201> {
  const projectId = projectIdOf(project);
  return projectId === undefined
    ? createPlatformFlow(client, input, apiRequestInit)
    : createFlow(client, projectId, input, apiRequestInit);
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
    const projectId = projectIdOf(project);
    return projectId === undefined
      ? await submitPlatformFlowStep(client, id, body, apiRequestInit)
      : await submitFlowStep(client, projectId, id, body, apiRequestInit);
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
  const projectId = projectIdOf(project);
  return projectId === undefined
    ? getPlatformFlowStep(client, id, apiRequestInit)
    : getFlowStep(client, projectId, id, apiRequestInit);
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

/**
 * Builds the options of one state-changing request on the signed-in session: credentials, and the
 * session's CSRF token (ADR 053 section 5) read first from the project's session CSRF endpoint.
 *
 * @param client - The element's API client.
 * @param projectId - The element's project.
 * @returns The `RequestInit` to pass to the write.
 */
export async function csrfRequestInit(
  client: ZitadelClient,
  projectId: string,
): Promise<RequestInit> {
  const { csrf_token } = await getMySessionCsrfToken(client, projectId, apiRequestInit);
  return { ...apiRequestInit, headers: { [CSRF_HEADER]: csrf_token } };
}

/**
 * Reads a page of items until the server reports no further page.
 *
 * @typeParam Item - The item the pages carry.
 * @param read - Reads the page after `pageToken`.
 * @returns Every item of every page.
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
 * Reads the signed-in user of the project.
 *
 * @param client - The client that calls the API.
 * @param projectId - The project the user signed in to.
 * @param init - The request options, carrying the session cookie.
 * @returns The user.
 */
export async function readMyUser(
  client: ZitadelClient,
  projectId: string,
  init: RequestInit,
): Promise<GetMyUser200> {
  return getMyUser(client, projectId, init);
}

/**
 * Reads the schema the signed-in user's attributes follow.
 *
 * @param client - The client that calls the API.
 * @param projectId - The project the user signed in to.
 * @param init - The request options, carrying the session cookie.
 * @returns The schema.
 */
export async function readMyUserSchema(
  client: ZitadelClient,
  projectId: string,
  init: RequestInit,
): Promise<GetMyUserSchema200> {
  return getMyUserSchema(client, projectId, init);
}

/**
 * Changes the signed-in user's attributes.
 *
 * @param client - The client that calls the API.
 * @param projectId - The project the user signed in to.
 * @param attributes - The attributes to write.
 * @param init - The request options, carrying the session cookie and CSRF token.
 * @returns The user as it is after the change.
 */
export async function patchMyUser(
  client: ZitadelClient,
  projectId: string,
  attributes: UpdateMyUserBodyAttributes,
  init: RequestInit,
): Promise<GetMyUser200> {
  return updateMyUser(client, projectId, { attributes }, init);
}

/**
 * Lists every session of the signed-in user, across pages.
 *
 * @param client - The client that calls the API.
 * @param projectId - The project the user signed in to.
 * @param init - The request options, carrying the session cookie.
 * @returns Every session.
 */
export async function listSessions(
  client: ZitadelClient,
  projectId: string,
  init: RequestInit,
): Promise<ListMySessions200SessionsItem[]> {
  return readAllPages(async (pageToken) => {
    const page = await listMySessions(client, projectId, { page_token: pageToken }, init);
    return { items: page.sessions, next: page.next_page_token };
  });
}

/**
 * Ends another session of the user. A session already gone is not an error.
 *
 * @param client - The client that calls the API.
 * @param projectId - The project the user signed in to.
 * @param sessionId - The ID of the session to end.
 * @param init - The request options, carrying the session cookie and CSRF token.
 */
export async function revokeOtherSession(
  client: ZitadelClient,
  projectId: string,
  sessionId: string,
  init: RequestInit,
): Promise<void> {
  try {
    await revokeSessionById(client.with({ token: undefined }), projectId, sessionId, init);
  } catch (error) {
    if (!(error instanceof SessNotFoundError)) {
      throw error;
    }
  }
}

/**
 * Reads whether the signed-in user has a password and when it was set.
 *
 * @param client - The client that calls the API.
 * @param projectId - The project the user signed in to.
 * @param init - The request options, carrying the session cookie.
 * @returns The password state.
 */
export async function readMyPasswordState(
  client: ZitadelClient,
  projectId: string,
  init: RequestInit,
): Promise<GetMyPasswordState200> {
  return getMyPasswordState(client, projectId, init);
}

/**
 * Changes the signed-in user's password.
 *
 * @param client - The client that calls the API.
 * @param projectId - The project the user signed in to.
 * @param passwords - The current and the new password.
 * @param init - The request options, carrying the session cookie and CSRF token.
 */
export async function changeMyPassword(
  client: ZitadelClient,
  projectId: string,
  passwords: UpdateMyPasswordBody,
  init: RequestInit,
): Promise<void> {
  await updateMyPassword(client, projectId, passwords, init);
}

/**
 * Lists every identity link of the signed-in user, across pages.
 *
 * @param client - The client that calls the API.
 * @param projectId - The project the user signed in to.
 * @param init - The request options, carrying the session cookie.
 * @returns Every identity link.
 */
export async function listIdentityLinks(
  client: ZitadelClient,
  projectId: string,
  init: RequestInit,
): Promise<ListMyIdentityLinks200IdentityLinksItem[]> {
  return readAllPages(async (pageToken) => {
    const page = await listMyIdentityLinks(client, projectId, { page_token: pageToken }, init);
    return { items: page.identity_links, next: page.next_page_token };
  });
}

/**
 * Removes an identity link of the signed-in user. A link already gone is not an error.
 *
 * @param client - The client that calls the API.
 * @param projectId - The project the user signed in to.
 * @param linkId - The ID of the link to remove.
 * @param init - The request options, carrying the session cookie and CSRF token.
 */
export async function unlinkIdentity(
  client: ZitadelClient,
  projectId: string,
  linkId: string,
  init: RequestInit,
): Promise<void> {
  try {
    await deleteMyIdentityLink(client, projectId, linkId, init);
  } catch (error) {
    if (!(error instanceof UserIdentityLinkNotFoundError)) {
      throw error;
    }
  }
}

/**
 * Lists every consent the signed-in user gave, across pages.
 *
 * @param client - The client that calls the API.
 * @param projectId - The project the user signed in to.
 * @param init - The request options, carrying the session cookie.
 * @returns Every consent.
 */
export async function listConsents(
  client: ZitadelClient,
  projectId: string,
  init: RequestInit,
): Promise<ListMyConsents200ConsentsItem[]> {
  return readAllPages(async (pageToken) => {
    const page = await listMyConsents(client, projectId, { page_token: pageToken }, init);
    return { items: page.consents, next: page.next_page_token };
  });
}

/**
 * Revokes one consent of the signed-in user. A consent already gone is not an error.
 *
 * @param client - The client that calls the API.
 * @param projectId - The project the user signed in to.
 * @param consentId - The ID of the consent to revoke.
 * @param init - The request options, carrying the session cookie and CSRF token.
 */
export async function revokeConsent(
  client: ZitadelClient,
  projectId: string,
  consentId: string,
  init: RequestInit,
): Promise<void> {
  try {
    await revokeMyConsent(client, projectId, consentId, init);
  } catch (error) {
    if (!(error instanceof ConsentNotFoundError)) {
      throw error;
    }
  }
}

/**
 * Revokes every consent the signed-in user gave.
 *
 * @param client - The client that calls the API.
 * @param projectId - The project the user signed in to.
 * @param init - The request options, carrying the session cookie and CSRF token.
 */
export async function revokeAllConsents(
  client: ZitadelClient,
  projectId: string,
  init: RequestInit,
): Promise<void> {
  await revokeMyConsents(client, projectId, init);
}

/**
 * Lists every passkey of the signed-in user, across pages.
 *
 * @param client - The client that calls the API.
 * @param projectId - The project the user signed in to.
 * @param init - The request options, carrying the session cookie.
 * @returns Every passkey.
 */
export async function listPasskeys(
  client: ZitadelClient,
  projectId: string,
  init: RequestInit,
): Promise<ListMyPasskeys200PasskeysItem[]> {
  return readAllPages(async (pageToken) => {
    const page = await listMyPasskeys(client, projectId, { page_token: pageToken }, init);
    return { items: page.passkeys, next: page.next_page_token };
  });
}

/**
 * Starts the registration of a passkey for the signed-in user.
 *
 * @param client - The client that calls the API.
 * @param projectId - The project the user signed in to.
 * @param init - The request options, carrying the session cookie and CSRF token.
 * @returns The registration to complete in the browser.
 */
export async function createPasskeyRegistration(
  client: ZitadelClient,
  projectId: string,
  authAttemptId: string,
  init: RequestInit,
): Promise<CreateMyPasskeyRegistration201> {
  return createMyPasskeyRegistration(client, projectId, { auth_attempt_id: authAttemptId }, init);
}

/**
 * Completes the registration of a passkey for the signed-in user.
 *
 * @param client - The client that calls the API.
 * @param projectId - The project the user signed in to.
 * @param registrationId - The ID of the registration.
 * @param body - The browser's answer to the registration.
 * @param init - The request options, carrying the session cookie and CSRF token.
 */
export async function completePasskeyRegistration(
  client: ZitadelClient,
  projectId: string,
  registrationId: string,
  body: CompleteMyPasskeyRegistrationBody,
  init: RequestInit,
): Promise<void> {
  await completeMyPasskeyRegistration(client, projectId, registrationId, body, init);
}

/**
 * Renames a passkey of the signed-in user.
 *
 * @param client - The client that calls the API.
 * @param projectId - The project the user signed in to.
 * @param passkeyId - The ID of the passkey.
 * @param name - The new name.
 * @param init - The request options, carrying the session cookie and CSRF token.
 */
export async function renamePasskey(
  client: ZitadelClient,
  projectId: string,
  passkeyId: string,
  name: string,
  init: RequestInit,
): Promise<void> {
  await updateMyPasskey(client, projectId, passkeyId, { name }, init);
}

/**
 * Deletes a passkey of the signed-in user. A passkey already gone is not an error.
 *
 * @param client - The client that calls the API.
 * @param projectId - The project the user signed in to.
 * @param passkeyId - The ID of the passkey.
 * @param init - The request options, carrying the session cookie and CSRF token.
 */
export async function deletePasskey(
  client: ZitadelClient,
  projectId: string,
  passkeyId: string,
  init: RequestInit,
): Promise<void> {
  try {
    await deleteMyPasskey(client, projectId, passkeyId, undefined, init);
  } catch (error) {
    if (!(error instanceof UserPasskeyNotFoundError)) {
      throw error;
    }
  }
}

/**
 * Deletes the signed-in user's account.
 *
 * @param client - The client that calls the API.
 * @param projectId - The project the user signed in to.
 * @param init - The request options, carrying the session cookie and CSRF token.
 */
export async function deleteAccount(
  client: ZitadelClient,
  projectId: string,
  init: RequestInit,
): Promise<void> {
  await deleteMyUser(client, projectId, init);
}

/**
 * Lists every team the signed-in user belongs to in the project, across all pages.
 *
 * @param client - The client that calls the API.
 * @param projectId - The project the user signed in to.
 * @param init - The request options, carrying the session cookie.
 * @returns The teams, each with the user's role and membership status.
 */
export async function listTeams(
  client: ZitadelClient,
  projectId: string,
  init: RequestInit,
): Promise<ListMyTeams200TeamsItem[]> {
  return readAllPages(async (pageToken) => {
    const page = await listMyTeams(client, projectId, { page_token: pageToken }, init);
    return { items: page.teams, next: page.next_page_token };
  });
}

/**
 * Lists every personal access token the signed-in user holds, across all pages.
 *
 * @param client - The client that calls the API.
 * @param init - The request options, carrying the session cookie.
 * @returns The tokens without their secret; each token is shown once, when created.
 */
export async function listApiKeys(
  client: ZitadelClient,
  init: RequestInit,
): Promise<ListMyPersonalAccessTokens200PersonalAccessTokensItem[]> {
  return readAllPages(async (pageToken) => {
    const page = await listMyPersonalAccessTokens(client, { page_token: pageToken }, init);
    return { items: page.personal_access_tokens, next: page.next_page_token };
  });
}

/**
 * Creates a personal access token for the signed-in user.
 *
 * @param client - The client that calls the API.
 * @param body - The name, scopes and expiry of the token.
 * @param init - The request options, carrying the session cookie and CSRF token.
 * @returns The new token, including its secret, which the server returns only once.
 */
export async function createApiKey(
  client: ZitadelClient,
  body: CreateMyPersonalAccessTokenBody,
  init: RequestInit,
): Promise<CreateMyPersonalAccessToken201> {
  return createMyPersonalAccessToken(client, body, init);
}

/**
 * Revokes one of the signed-in user's personal access tokens.
 *
 * @param client - The client that calls the API.
 * @param id - The token's ID.
 * @param init - The request options, carrying the session cookie and CSRF token.
 */
export async function revokeApiKey(
  client: ZitadelClient,
  id: string,
  init: RequestInit,
): Promise<void> {
  return revokeMyPersonalAccessToken(client, id, init);
}
