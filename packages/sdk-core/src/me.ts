/**
 * The server read of the signed-in user's own data, the counterpart of the browser hooks such as
 * `useMyProfile`.
 *
 * Every meta-framework SDK wraps `createMe` in its `getMe`, so each read runs the same way in
 * every framework: with the session token its middleware verified, against the backend and the
 * project it verified the token for.
 *
 * @module
 */
import {
  getMyPasswordState,
  getMySession,
  getMyUser,
  getMyUserSchema,
  listMyConsents,
  listMyIdentityLinks,
  listMyPasskeys,
  listMyPersonalAccessTokens,
  listMyProjects,
  listMySessions,
  listMyTeams,
} from "@zitadel/api/generated/endpoints/zitadelNextGen";
import type {
  GetMyPasswordState200,
  GetMyPasswordStateParams,
  GetMySession200,
  GetMySessionParams,
  GetMyUser200,
  GetMyUserParams,
  GetMyUserSchema200,
  GetMyUserSchemaParams,
  ListMyConsents200,
  ListMyConsentsParams,
  ListMyIdentityLinks200,
  ListMyIdentityLinksParams,
  ListMyPasskeys200,
  ListMyPasskeysParams,
  ListMyPersonalAccessTokens200,
  ListMyPersonalAccessTokensParams,
  ListMyProjects200,
  ListMyProjectsParams,
  ListMySessions200,
  ListMySessionsParams,
  ListMyTeams200,
  ListMyTeamsParams,
} from "@zitadel/api/generated/model";
import { ZitadelClient } from "@zitadel/api/runtime/client";

import { isJwtShaped } from "./jwt.js";
import {
  SERVER_SESSION_COOKIE,
  type ZitadelAuthResult,
  type ZitadelServerConnection,
} from "./middleware.js";
import { projectScopedReads } from "./resources/self-reads.js";

/**
 * The signed-in user's own data, read on the server with the session of the current request.
 *
 * `getMe()` returns it when someone is signed in, and `null` otherwise. Each method is one read of
 * the API, made when it is called: nothing is cached or shared between calls, so call a method once
 * per request and pass its answer down. Each method takes the same options as the browser hook of
 * the same name and resolves with the same data as that hook's `data`, and each rejects when the
 * backend refuses the read or cannot be reached.
 *
 * The reads go straight to the backend, never through the app's own proxy path. An opaque session
 * token is sent as the server's session cookie, and a JWT as the bearer token, which is how the
 * backend accepts each. The project is filled in on every read that takes one, unless the options
 * name a project themselves.
 *
 * @example
 * ```ts
 * const me = await getMe();
 * if (me === null) {
 *   return null;
 * }
 * const profile = await me.profile();
 * ```
 */
export interface ZitadelMe {
  /**
   * Reads the signed-in user's own profile, the data of the browser hook `useMyProfile`.
   *
   * @param options - The query parameters of the read, as `useMyProfile` takes them.
   * @returns The profile.
   * @throws The API error when the backend refuses the read, and a network error when it cannot be
   *   reached.
   */
  profile(options?: GetMyUserParams): Promise<GetMyUser200>;
  /**
   * Reads the schema that describes the signed-in user's profile fields, the data of the browser
   * hook `useMyUserSchema`.
   *
   * @param options - The query parameters of the read, as `useMyUserSchema` takes them.
   * @returns The user schema.
   * @throws The API error when the backend refuses the read, and a network error when it cannot be
   *   reached.
   */
  userSchema(options?: GetMyUserSchemaParams): Promise<GetMyUserSchema200>;
  /**
   * Reads the details of the signed-in user's current session, the data of the browser hook
   * `useMySessionDetails`.
   *
   * @param options - The query parameters of the read, as `useMySessionDetails` takes them.
   * @returns The session details.
   * @throws The API error when the backend refuses the read, and a network error when it cannot be
   *   reached.
   */
  sessionDetails(options?: GetMySessionParams): Promise<GetMySession200>;
  /**
   * Reads the signed-in user's sessions, the data of the browser hook `useMySessions`.
   *
   * @param options - The query parameters of the read, as `useMySessions` takes them.
   * @returns One page of sessions.
   * @throws The API error when the backend refuses the read, and a network error when it cannot be
   *   reached.
   */
  sessions(options?: ListMySessionsParams): Promise<ListMySessions200>;
  /**
   * Reads the signed-in user's passkeys, the data of the browser hook `useMyPasskeys`.
   *
   * @param options - The query parameters of the read, as `useMyPasskeys` takes them.
   * @returns One page of passkeys.
   * @throws The API error when the backend refuses the read, and a network error when it cannot be
   *   reached.
   */
  passkeys(options?: ListMyPasskeysParams): Promise<ListMyPasskeys200>;
  /**
   * Reads the identity provider accounts linked to the signed-in user, the data of the browser hook
   * `useMyIdentityLinks`.
   *
   * @param options - The query parameters of the read, as `useMyIdentityLinks` takes them.
   * @returns One page of identity links.
   * @throws The API error when the backend refuses the read, and a network error when it cannot be
   *   reached.
   */
  identityLinks(options?: ListMyIdentityLinksParams): Promise<ListMyIdentityLinks200>;
  /**
   * Reads the consents the signed-in user has granted, the data of the browser hook
   * `useMyConsents`.
   *
   * @param options - The query parameters of the read, as `useMyConsents` takes them.
   * @returns One page of consents.
   * @throws The API error when the backend refuses the read, and a network error when it cannot be
   *   reached.
   */
  consents(options?: ListMyConsentsParams): Promise<ListMyConsents200>;
  /**
   * Reads whether the signed-in user has a password, and its state, the data of the browser hook
   * `useMyPasswordState`.
   *
   * @param options - The query parameters of the read, as `useMyPasswordState` takes them.
   * @returns The password state.
   * @throws The API error when the backend refuses the read, and a network error when it cannot be
   *   reached.
   */
  passwordState(options?: GetMyPasswordStateParams): Promise<GetMyPasswordState200>;
  /**
   * Reads the signed-in user's personal access tokens, the data of the browser hook
   * `useMyAccessTokens`.
   *
   * @param options - The query parameters of the read, as `useMyAccessTokens` takes them.
   * @returns One page of personal access tokens, without their secrets.
   * @throws The API error when the backend refuses the read, and a network error when it cannot be
   *   reached.
   */
  accessTokens(options?: ListMyPersonalAccessTokensParams): Promise<ListMyPersonalAccessTokens200>;
  /**
   * Reads the teams the signed-in user belongs to, the data of the browser hook `useMyTeams`.
   *
   * @param options - The query parameters of the read, as `useMyTeams` takes them.
   * @returns One page of teams.
   * @throws The API error when the backend refuses the read, and a network error when it cannot be
   *   reached.
   */
  teams(options?: ListMyTeamsParams): Promise<ListMyTeams200>;
  /**
   * Reads the projects the signed-in user can reach, the data of the browser hook `useMyProjects`.
   *
   * @param options - The query parameters of the read, as `useMyProjects` takes them.
   * @returns One page of projects.
   * @throws The API error when the backend refuses the read, and a network error when it cannot be
   *   reached.
   */
  projects(options?: ListMyProjectsParams): Promise<ListMyProjects200>;
}

/**
 * One generated self-scoped read: it takes the client, the query parameters and the request
 * options, and resolves with the answer.
 *
 * @typeParam P - The query parameters of the read.
 * @typeParam D - The answer of the read.
 */
type SelfRead<P, D> = (client: ZitadelClient, params?: P, options?: RequestInit) => Promise<D>;

/**
 * Builds the signed-in user's server read for one request, or returns `null` when nobody is signed
 * in.
 *
 * A meta-framework SDK calls it in its `getMe` with the auth result of the request and the
 * connection its middleware judged that result by. It answers `null` when the result is signed
 * out, and when there is no connection or no project, because then no session counts.
 *
 * @param auth - The auth result of the request, as the SDK's `getAuth` returns it.
 * @param connection - The backend and the project the middleware judged the session by, or
 *   `undefined` when the middleware did not run.
 * @returns The reads of the signed-in user's own data, or `null`.
 *
 * @example
 * ```ts
 * import { createMe, type ZitadelMe } from "@zitadel/sdk-core/me";
 *
 * export async function getMe(event: RequestEvent): Promise<ZitadelMe | null> {
 *   return createMe(getAuth(event), event.locals.zitadelConnection);
 * }
 * ```
 *
 * @internal
 */
export function createMe(
  auth: ZitadelAuthResult,
  connection: ZitadelServerConnection | undefined,
): ZitadelMe | null {
  if (!auth.isAuthenticated || !connection?.projectId) {
    return null;
  }
  const read = selfReader(auth.session.token, connection.url, connection.projectId);
  return {
    profile(options) {
      return read("getMyUser", getMyUser, options);
    },
    userSchema(options) {
      return read("getMyUserSchema", getMyUserSchema, options);
    },
    sessionDetails(options) {
      return read("getMySession", getMySession, options);
    },
    sessions(options) {
      return read("listMySessions", listMySessions, options);
    },
    passkeys(options) {
      return read("listMyPasskeys", listMyPasskeys, options);
    },
    identityLinks(options) {
      return read("listMyIdentityLinks", listMyIdentityLinks, options);
    },
    consents(options) {
      return read("listMyConsents", listMyConsents, options);
    },
    passwordState(options) {
      return read("getMyPasswordState", getMyPasswordState, options);
    },
    accessTokens(options) {
      return read("listMyPersonalAccessTokens", listMyPersonalAccessTokens, options);
    },
    teams(options) {
      return read("listMyTeams", listMyTeams, options);
    },
    projects(options) {
      return read("listMyProjects", listMyProjects, options);
    },
  };
}

/**
 * Returns the function that runs one self-scoped read with a session token.
 *
 * A JWT goes as the bearer token, and any other token as the server's session cookie, the
 * credential the backend takes for each. The project goes as `project_id` on every read whose
 * operation takes it, and a `project_id` in the options is sent as given. One the options leave
 * out, `undefined` or `null` takes the session's project, so a read never goes out without one, as
 * the browser stores do. The backend refuses a project that is not the session's.
 *
 * @param token - The verified session token of the request.
 * @param url - The full URL of the Zitadel backend.
 * @param projectId - The project the session counts in.
 * @returns The function that runs a read by its operation name, its generated function and its
 *   options.
 */
function selfReader(
  token: string,
  url: string,
  projectId: string,
): <P, D>(operation: string, call: SelfRead<P, D>, params: P | undefined) => Promise<D> {
  const bearer = isJwtShaped(token);
  const client = bearer
    ? new ZitadelClient({ baseUrl: url, token })
    : new ZitadelClient({ baseUrl: url });
  const init: RequestInit = bearer
    ? {}
    : { headers: { cookie: `${SERVER_SESSION_COOKIE}=${token}` } };
  return function read<P, D>(
    operation: string,
    call: SelfRead<P, D>,
    params: P | undefined,
  ): Promise<D> {
    if (!projectScopedReads.has(operation)) {
      return call(client, params, init);
    }
    const given = params as Readonly<Record<string, unknown>> | undefined;
    const withProject = { ...given, project_id: given?.project_id ?? projectId };
    return call(client, withProject as P, init);
  };
}
