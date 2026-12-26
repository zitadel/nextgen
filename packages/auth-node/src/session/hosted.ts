import { ZitadelAccessToken, type ZitadelSecret } from "../credential/credential.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import type {
  ZitadelProjectId,
  ZitadelServerSessionId,
  ZitadelSessionId,
  ZitadelUserId,
} from "../identifier/identifiers.ts";
import { type ZitadelCallOptions, type ZitadelClock, systemClock } from "../port/port.ts";
import {
  cookieName,
  readCookies,
  setCookie,
  ZitadelUserSession,
  type ZitadelUserSessionSource,
} from "./session.ts";

const hostedCookie = "zitadel_session";

export interface ZitadelHostedSessionOptions {
  readonly projectId: ZitadelProjectId;
  /**
   * The proxy adds it to the call that completes a login, and to no other.
   */
  readonly projectSecret: ZitadelSecret;
  readonly fetch: typeof fetch;
  readonly clock?: ZitadelClock | undefined;
}

/**
 * The session of the Zitadel web components. It lives at ZITADEL, and the cookie
 * holds its token. The `sessionSource` option of Setup takes it.
 *
 * @example
 * ```ts
 * const hosted = new ZitadelHostedSession({ projectId, projectSecret, fetch: globalThis.fetch });
 * const auth = new ZitadelAuth(config, { sessionSource: hosted });
 * ```
 */
export class ZitadelHostedSession implements ZitadelUserSessionSource {
  readonly projectId: ZitadelProjectId;
  readonly projectSecret: ZitadelSecret;
  readonly fetch: typeof fetch;
  readonly #clock: ZitadelClock;
  #server: string | undefined;
  #secure = true;

  /**
   * @throws ZitadelAuthError `config_invalid`
   */
  constructor(options: ZitadelHostedSessionOptions) {
    for (const name of ["projectId", "projectSecret", "fetch"] as const) {
      if (!options[name]) {
        throw new ZitadelAuthError("config_invalid", { field: name });
      }
    }
    this.projectId = options.projectId;
    this.projectSecret = options.projectSecret;
    this.fetch = options.fetch;
    this.#clock = options.clock ?? systemClock;
  }

  /**
   * A copy that asks this server. The constructor of `ZitadelAuth` calls it with
   * the issuer. With `insecure` the cookie has no `__Host-` prefix.
   */
  forServer(server: string, insecure: boolean): ZitadelHostedSession {
    const copy = new ZitadelHostedSession({
      projectId: this.projectId,
      projectSecret: this.projectSecret,
      fetch: this.fetch,
      clock: this.#clock,
    });
    copy.#server = server;
    copy.#secure = !insecure;
    return copy;
  }

  /**
   * The name of the cookie of the application.
   */
  get cookieName(): string {
    return cookieName(`${hostedCookie}_${this.projectId}`, this.#secure);
  }

  async load(
    request: Request,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelUserSession | undefined> {
    const value = readCookies(request).get(this.cookieName);
    if (value === undefined) {
      return undefined;
    }
    const response = await this.#call("GET", "sessions/me", value, {}, options);
    if ([401, 403, 404].includes(response.status)) {
      await response.body?.cancel();
      return undefined;
    }
    const answer = await this.#json(response);
    const { session_id: id, project_id: project, user_id: user, expires_at: expires } = answer;
    const expiresAt = typeof expires === "string" ? new Date(expires) : undefined;
    const now = this.#clock.now();
    // A session of another project does not count.
    if (
      project !== this.projectId ||
      typeof user !== "string" ||
      user === "" ||
      (expiresAt !== undefined && !(now < expiresAt))
    ) {
      return undefined;
    }
    return new ZitadelUserSession(
      {
        id: String(id) as ZitadelSessionId,
        userId: user as ZitadelUserId,
        serverSessionId: String(id) as ZitadelServerSessionId,
        tokens: {
          accessToken: ZitadelAccessToken.from(value),
          expiresAt,
          refreshToken: undefined,
          idToken: undefined,
          scopes: [],
        },
        createdAt: now,
        lastUsed: now,
      },
      { clock: this.#clock },
    );
  }

  /**
   * Changes nothing, because ZITADEL holds the session.
   */
  save(): Promise<readonly string[]> {
    return Promise.resolve([]);
  }

  /**
   * Ends the session at ZITADEL and clears the cookie.
   */
  async end(session: ZitadelUserSession, options?: ZitadelCallOptions): Promise<readonly string[]> {
    const clear = [setCookie(this.cookieName, "", 0, this.#secure)];
    const token = session.tokens.accessToken?.reveal();
    if (!token) {
      return clear;
    }
    const csrf = await this.#call("GET", "sessions/me/csrf", token, {}, options);
    if (csrf.status === 401) {
      await csrf.body?.cancel();
      return clear;
    }
    const { csrf_token: proof } = await this.#json(csrf);
    const ended = await this.#call(
      "DELETE",
      "sessions/me",
      token,
      { "x-zitadel-csrf": String(proof) },
      options,
    );
    await ended.body?.cancel();
    if (ended.status >= 300 && ended.status !== 401 && ended.status !== 404) {
      throw new ZitadelAuthError("server_refused", {});
    }
    return clear;
  }

  async #call(
    method: string,
    path: string,
    token: string,
    headers: Record<string, string>,
    options?: ZitadelCallOptions,
  ): Promise<Response> {
    if (this.#server === undefined) {
      throw new ZitadelAuthError("config_invalid", { field: "server" });
    }
    const base = this.#server.replace(/\/$/, "");
    const url = `${base}/api/v1/projects/${encodeURIComponent(this.projectId)}/${path}`;
    const timeout = AbortSignal.timeout(10_000);
    const signal = options?.signal ? AbortSignal.any([options.signal, timeout]) : timeout;
    try {
      return await this.fetch(url, {
        method,
        headers: { ...headers, cookie: `__Host-${hostedCookie}=${token}` },
        redirect: "manual",
        signal,
      });
    } catch (cause) {
      throw new ZitadelAuthError("server_unavailable", {}, { cause });
    }
  }

  async #json(response: Response): Promise<Record<string, unknown>> {
    if (!response.ok) {
      await response.body?.cancel();
      throw new ZitadelAuthError(
        response.status >= 500 || response.status === 429 ? "server_unavailable" : "server_refused",
        {},
      );
    }
    try {
      return (await response.json()) as Record<string, unknown>;
    } catch {
      throw new ZitadelAuthError("server_refused", {});
    }
  }
}
