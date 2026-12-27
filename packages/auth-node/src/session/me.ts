/**
 * Values for the query of a read. A `project_id` names the project of the path,
 * else it is the project of the application.
 */
export type ZitadelMeQuery = Readonly<Record<string, string>> | URLSearchParams;

/**
 * One call to ZITADEL with the session token of the user.
 */
export type ZitadelMeRead = (
  path: string,
  inProject: boolean,
  query?: ZitadelMeQuery,
) => Promise<unknown>;

/**
 * Reads the own data of the signed-in user of the hosted mode. Each method is
 * one call to ZITADEL and gives the JSON document of the answer. A refusal is
 * `server_refused`, and no answer is `server_unavailable`.
 *
 * @example
 * ```ts
 * const profile = await auth.me(session)?.profile();
 * ```
 */
export class ZitadelMe {
  readonly #read: ZitadelMeRead;

  constructor(read: ZitadelMeRead) {
    this.#read = read;
  }

  /**
   * The own user.
   */
  profile(query?: ZitadelMeQuery): Promise<unknown> {
    return this.#read("users/me", true, query);
  }

  /**
   * Describes the fields of the own user.
   */
  userSchema(query?: ZitadelMeQuery): Promise<unknown> {
    return this.#read("users/me/schema", true, query);
  }

  /**
   * The details of the current session.
   */
  sessionDetails(query?: ZitadelMeQuery): Promise<unknown> {
    return this.#read("sessions/me", true, query);
  }

  /**
   * The own sessions.
   */
  sessions(query?: ZitadelMeQuery): Promise<unknown> {
    return this.#read("users/me/sessions", true, query);
  }

  /**
   * The own passkeys.
   */
  passkeys(query?: ZitadelMeQuery): Promise<unknown> {
    return this.#read("users/me/passkeys", true, query);
  }

  /**
   * The linked accounts of identity providers.
   */
  identityLinks(query?: ZitadelMeQuery): Promise<unknown> {
    return this.#read("users/me/identity_links", true, query);
  }

  /**
   * The granted consents.
   */
  consents(query?: ZitadelMeQuery): Promise<unknown> {
    return this.#read("users/me/consents", true, query);
  }

  /**
   * Whether the user has a password.
   */
  passwordState(query?: ZitadelMeQuery): Promise<unknown> {
    return this.#read("users/me/password", true, query);
  }

  /**
   * The own personal access tokens of the platform, without their secrets.
   */
  accessTokens(query?: ZitadelMeQuery): Promise<unknown> {
    return this.#read("users/me/personal_access_tokens", false, query);
  }

  /**
   * The teams of the user.
   */
  teams(query?: ZitadelMeQuery): Promise<unknown> {
    return this.#read("users/me/teams", true, query);
  }
}
