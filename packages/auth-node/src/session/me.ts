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
  readonly #read: (
    path: string,
    inProject: boolean,
    query?: Readonly<Record<string, string>> | URLSearchParams,
  ) => Promise<unknown>;

  constructor(
    read: (
      path: string,
      inProject: boolean,
      query?: Readonly<Record<string, string>> | URLSearchParams,
    ) => Promise<unknown>,
  ) {
    this.#read = read;
  }

  /**
   * The own user.
   */
  profile(query?: Readonly<Record<string, string>> | URLSearchParams): Promise<unknown> {
    return this.#read("users/me", true, query);
  }

  /**
   * Describes the fields of the own user.
   */
  userSchema(query?: Readonly<Record<string, string>> | URLSearchParams): Promise<unknown> {
    return this.#read("users/me/schema", true, query);
  }

  /**
   * The details of the current session.
   */
  sessionDetails(query?: Readonly<Record<string, string>> | URLSearchParams): Promise<unknown> {
    return this.#read("sessions/me", true, query);
  }

  /**
   * The own sessions.
   */
  sessions(query?: Readonly<Record<string, string>> | URLSearchParams): Promise<unknown> {
    return this.#read("users/me/sessions", true, query);
  }

  /**
   * The own passkeys.
   */
  passkeys(query?: Readonly<Record<string, string>> | URLSearchParams): Promise<unknown> {
    return this.#read("users/me/passkeys", true, query);
  }

  /**
   * The linked accounts of identity providers.
   */
  identityLinks(query?: Readonly<Record<string, string>> | URLSearchParams): Promise<unknown> {
    return this.#read("users/me/identity_links", true, query);
  }

  /**
   * The granted consents.
   */
  consents(query?: Readonly<Record<string, string>> | URLSearchParams): Promise<unknown> {
    return this.#read("users/me/consents", true, query);
  }

  /**
   * Whether the user has a password.
   */
  passwordState(query?: Readonly<Record<string, string>> | URLSearchParams): Promise<unknown> {
    return this.#read("users/me/password", true, query);
  }

  /**
   * The own personal access tokens of the platform, without their secrets.
   */
  accessTokens(query?: Readonly<Record<string, string>> | URLSearchParams): Promise<unknown> {
    return this.#read("users/me/personal_access_tokens", false, query);
  }

  /**
   * The teams of the user.
   */
  teams(query?: Readonly<Record<string, string>> | URLSearchParams): Promise<unknown> {
    return this.#read("users/me/teams", true, query);
  }
}
