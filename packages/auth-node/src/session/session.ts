import type { ZitadelAccessToken } from "../credential/credential.ts";
import type { ZitadelDialect, ZitadelPrincipal } from "../dialect/dialect.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import type {
  ZitadelResourceUrl,
  ZitadelServerSessionId,
  ZitadelSessionId,
  ZitadelTeamId,
  ZitadelUserId,
  ZitadelProjectId,
} from "../identifier/identifier.ts";
import type { ZitadelClaims } from "../jose/jose.ts";
import {
  fromWireTokens,
  toWireTokens,
  type ZitadelTokenRenewer,
  type ZitadelTokenSet,
  type ZitadelWireTokens,
} from "../grant/grant.ts";
import {
  type ZitadelCallOptions,
  type ZitadelClock,
  type ZitadelLocker,
  systemClock,
  ZitadelMemoryLocker,
} from "../port/port.ts";
import { ZitadelCookieSession, ZitadelHostedSession, ZitadelStoredSession } from "./sources.ts";

/**
 * The values of one {@link ZitadelUserSession}.
 */
export interface ZitadelUserSessionFields {
  readonly id: ZitadelSessionId;
  readonly userId: ZitadelUserId;
  readonly serverSessionId?: ZitadelServerSessionId | undefined;
  readonly team?: ZitadelTeamId | undefined;
  readonly authTime?: Date | undefined;
  readonly acr?: string | undefined;
  readonly amr?: readonly string[] | undefined;
  readonly actor?: ZitadelUserId | undefined;
  readonly claims?: ZitadelClaims | undefined;
  /**
   * These three name the user. Only the hosted session knows them.
   */
  readonly identifier?: string | undefined;
  readonly identifierProperty?: string | undefined;
  readonly display?: string | undefined;
  readonly tokens: ZitadelTokenSet;
  readonly resourceTokens?: ReadonlyMap<ZitadelResourceUrl, ZitadelTokenSet> | undefined;
  /**
   * The APIs that the login asked for, each with its ZITADEL v4 project.
   */
  readonly requestedResources?:
    | ReadonlyMap<ZitadelResourceUrl, ZitadelProjectId | undefined>
    | undefined;
  readonly createdAt: Date;
  readonly lastUsed: Date;
}

/**
 * What a source knows about a loaded session. Changed copies share it.
 */
interface Storage {
  /**
   * It came from a store, so it is updated and never created again.
   */
  stored: boolean;
  /**
   * How many cookie chunks the browser holds.
   */
  chunks: number;
  /**
   * The address of the application, for a login page of a hosted session.
   */
  origin?: string | undefined;
}

const storage = new WeakMap<ZitadelUserSession, Storage>();

export function storageOf(session: ZitadelUserSession): Storage {
  let found = storage.get(session);
  if (found === undefined) {
    found = { stored: false, chunks: 0 };
    storage.set(session, found);
  }
  return found;
}

/**
 * A logged-in user. It is pure data: {@link ZitadelUserSession.accessToken} does
 * no I/O, because the session is renewed before the handler runs.
 *
 * @example
 * ```ts
 * const next = session.with({ team });
 * ```
 */
export class ZitadelUserSession {
  readonly #fields: ZitadelUserSessionFields;
  readonly #clock: ZitadelClock;
  readonly #unavailable: ZitadelAuthError | undefined;

  constructor(
    fields: ZitadelUserSessionFields,
    state: {
      readonly clock?: ZitadelClock | undefined;
      /**
       * Why an expired token could not be renewed.
       */
      readonly unavailable?: ZitadelAuthError | undefined;
    } = {},
  ) {
    this.#fields = Object.freeze({ ...fields });
    this.#clock = state.clock ?? systemClock;
    this.#unavailable = state.unavailable;
    Object.freeze(this);
  }

  get id(): ZitadelSessionId {
    return this.#fields.id;
  }

  get userId(): ZitadelUserId {
    return this.#fields.userId;
  }

  get serverSessionId(): ZitadelServerSessionId | undefined {
    return this.#fields.serverSessionId;
  }

  get team(): ZitadelTeamId | undefined {
    return this.#fields.team;
  }

  get authTime(): Date | undefined {
    return this.#fields.authTime;
  }

  get acr(): string | undefined {
    return this.#fields.acr;
  }

  get amr(): readonly string[] {
    return this.#fields.amr ?? [];
  }

  get actor(): ZitadelUserId | undefined {
    return this.#fields.actor;
  }

  get claims(): ZitadelClaims {
    return this.#fields.claims ?? {};
  }

  get identifier(): string | undefined {
    return this.#fields.identifier;
  }

  get identifierProperty(): string | undefined {
    return this.#fields.identifierProperty;
  }

  /**
   * The name to show. Without it, show `identifier`, else `userId`.
   */
  get display(): string | undefined {
    return this.#fields.display;
  }

  get tokens(): ZitadelTokenSet {
    return this.#fields.tokens;
  }

  get createdAt(): Date {
    return this.#fields.createdAt;
  }

  get lastUsed(): Date {
    return this.#fields.lastUsed;
  }

  get resourceTokens(): ReadonlyMap<ZitadelResourceUrl, ZitadelTokenSet> {
    return new Map(this.#fields.resourceTokens);
  }

  get requestedResources(): ReadonlyMap<ZitadelResourceUrl, ZitadelProjectId | undefined> {
    return new Map(this.#fields.requestedResources);
  }

  /**
   * The current access token.
   *
   * @throws ZitadelAuthError `try_again` or `login_required` if it expired and was not renewed.
   */
  accessToken(): ZitadelAccessToken {
    return this.#token(this.#fields.tokens);
  }

  /**
   * The token for one API, in the same way.
   */
  accessTokenFor(resource: ZitadelResourceUrl): ZitadelAccessToken {
    return this.#token(this.#fields.resourceTokens?.get(resource));
  }

  /**
   * A changed copy. The session itself never changes.
   */
  with(
    changes: Partial<ZitadelUserSessionFields>,
    unavailable?: ZitadelAuthError,
  ): ZitadelUserSession {
    const next = new ZitadelUserSession(
      { ...this.#fields, ...changes },
      {
        clock: this.#clock,
        unavailable: unavailable ?? (changes.tokens ? undefined : this.#unavailable),
      },
    );
    storage.set(next, storageOf(this));
    return next;
  }

  /**
   * The caller, as guards and deciders read it.
   */
  principal(dialect: ZitadelDialect): ZitadelPrincipal {
    const claims: Record<string, unknown> = {
      ...this.claims,
      sub: this.userId,
      sid: this.serverSessionId ?? this.id,
      // The ID token does not name the granted scopes. The token set does.
      ...(this.claims.scope === undefined &&
        this.tokens.scopes.length > 0 && { scope: this.tokens.scopes.join(" ") }),
      ...(this.acr !== undefined && { acr: this.acr }),
      ...(this.amr.length > 0 && { amr: this.amr }),
      ...(this.authTime !== undefined && { auth_time: Math.floor(this.authTime.getTime() / 1000) }),
      ...(this.actor !== undefined && { act: { sub: this.actor } }),
    };
    const principal = dialect.principal(claims, this.tokens.accessToken);
    return this.team === undefined ? principal : principal.withTeam(this.team);
  }

  toJSON(): Readonly<Record<string, unknown>> {
    return { id: this.id, userId: this.userId, team: this.team };
  }

  #token(set: ZitadelTokenSet | undefined): ZitadelAccessToken {
    if (set === undefined) {
      throw new ZitadelAuthError("login_required", { loginUrl: undefined });
    }
    if (set.expiresAt !== undefined && set.expiresAt <= this.#clock.now()) {
      throw this.#unavailable ?? new ZitadelAuthError("try_again", {});
    }
    return set.accessToken;
  }
}

interface WireSession {
  readonly id: string;
  readonly user_id: string;
  readonly server_session_id?: string | undefined;
  readonly team?: string | undefined;
  readonly auth_time?: number | undefined;
  readonly acr?: string | undefined;
  readonly amr?: readonly string[] | undefined;
  readonly actor?: string | undefined;
  readonly claims?: ZitadelClaims | undefined;
  readonly tokens: ZitadelWireTokens;
  // An API without a token yet has no `access_token`.
  readonly resources?:
    | Readonly<Record<string, ZitadelWireTokens & { readonly project?: string | undefined }>>
    | undefined;
  readonly created_at: number;
  readonly last_used: number;
}

const seconds = (date: Date): number => Math.floor(date.getTime() / 1000);

const date = (value: number): Date => new Date(value * 1000);

/**
 * The plain form of a session, equal in all libraries. Seal it before it leaves the process.
 *
 * @example
 * ```ts
 * const data = encodeSession(session);
 * ```
 */
export function encodeSession(session: ZitadelUserSession): string {
  const names = new Set([...session.requestedResources.keys(), ...session.resourceTokens.keys()]);
  const resources = [...names].map((name) => {
    const set = session.resourceTokens.get(name);
    const project = session.requestedResources.get(name);
    return [name, { ...(set && toWireTokens(set)), project }] as const;
  });
  return JSON.stringify({
    id: session.id,
    user_id: session.userId,
    server_session_id: session.serverSessionId,
    team: session.team,
    auth_time: session.authTime && seconds(session.authTime),
    acr: session.acr,
    amr: session.amr.length > 0 ? session.amr : undefined,
    actor: session.actor,
    claims: session.claims,
    tokens: toWireTokens(session.tokens),
    resources: resources.length > 0 ? Object.fromEntries(resources) : undefined,
    created_at: seconds(session.createdAt),
    last_used: seconds(session.lastUsed),
  } satisfies WireSession);
}

/**
 * The session of its stored form.
 *
 * @example
 * ```ts
 * const session = decodeSession(data);
 * ```
 */
export function decodeSession(
  text: string,
  clock: ZitadelClock = systemClock,
): ZitadelUserSession | undefined {
  try {
    const wire = JSON.parse(text) as WireSession;
    return new ZitadelUserSession(
      {
        id: wire.id as ZitadelSessionId,
        userId: wire.user_id as ZitadelUserId,
        serverSessionId: wire.server_session_id as ZitadelServerSessionId | undefined,
        team: wire.team as ZitadelTeamId | undefined,
        authTime: wire.auth_time ? date(wire.auth_time) : undefined,
        acr: wire.acr,
        amr: wire.amr,
        actor: wire.actor as ZitadelUserId | undefined,
        claims: wire.claims,
        tokens: fromWireTokens(wire.tokens),
        resourceTokens: new Map(
          Object.entries(wire.resources ?? {})
            .filter(([, set]) => set.access_token !== undefined)
            .map(([name, set]) => [name as ZitadelResourceUrl, fromWireTokens(set)] as const),
        ),
        requestedResources: new Map(
          Object.entries(wire.resources ?? {}).map(
            ([name, set]) =>
              [name as ZitadelResourceUrl, set.project as ZitadelProjectId | undefined] as const,
          ),
        ),
        createdAt: date(wire.created_at),
        lastUsed: date(wire.last_used),
      },
      { clock },
    );
  } catch {
    return undefined;
  }
}

/**
 * Where sessions live. `save` and `end` return the cookies to apply.
 */
export interface ZitadelUserSessionSource {
  load(request: Request, options?: ZitadelCallOptions): Promise<ZitadelUserSession | undefined>;

  save(session: ZitadelUserSession, options?: ZitadelCallOptions): Promise<readonly string[]>;

  end(session: ZitadelUserSession, options?: ZitadelCallOptions): Promise<readonly string[]>;
}

/**
 * A loaded session with the cookies that the response must set.
 */
export interface ZitadelOpenedSession {
  readonly session: ZitadelUserSession | undefined;
  readonly cookies: readonly string[];
}

/**
 * The calls that load and change sessions.
 *
 * @example
 * ```ts
 * const session = await auth.sessions.load(request);
 * ```
 */
export class ZitadelSessions {
  readonly #source: ZitadelUserSessionSource;
  readonly #renewer: ZitadelTokenRenewer | undefined;
  readonly #clock: ZitadelClock;
  readonly #loginUrl: (team: ZitadelTeamId | undefined, origin?: string) => URL | undefined;
  readonly #locker: ZitadelLocker;
  readonly #leaseSeconds: number;

  constructor(options: {
    readonly source: ZitadelUserSessionSource;
    readonly renewer?: ZitadelTokenRenewer | undefined;
    readonly clock?: ZitadelClock | undefined;
    /**
     * The address that starts a login, for `login_required`.
     */
    readonly loginUrl?:
      | ((team: ZitadelTeamId | undefined, origin?: string) => URL | undefined)
      | undefined;
    /**
     * Lets one server at a time renew a stored session. Default: this process only.
     */
    readonly locker?: ZitadelLocker | undefined;
    readonly timeoutMs?: number | undefined;
  }) {
    this.#locker = options.locker ?? new ZitadelMemoryLocker();
    this.#leaseSeconds = Math.ceil((options.timeoutMs ?? 10_000) / 1000) * 3;
    this.#source = options.source;
    this.#renewer = options.renewer;
    this.#clock = options.clock ?? systemClock;
    this.#loginUrl = options.loginUrl ?? (() => undefined);
  }

  /**
   * The source of the hosted login, if the sessions are those of it.
   * @internal
   */
  get hosted(): ZitadelHostedSession | undefined {
    return this.#source instanceof ZitadelHostedSession ? this.#source : undefined;
  }

  /**
   * Loads the session and renews its token when it is about to expire. Apply the
   * returned cookies to the response.
   */
  async open(request: Request, options?: ZitadelCallOptions): Promise<ZitadelOpenedSession> {
    // The hosted session needs no renewal, and says what to do with its cookie.
    if (this.#source instanceof ZitadelHostedSession) {
      return this.#source.probe(request, options);
    }
    const session = await this.#source.load(request, options);
    if (session === undefined) {
      // A session past its idle or maximum life is refused, and its cookie is cleared.
      return { session: undefined, cookies: await this.#expired(request, options) };
    }
    const { expiresAt, refreshToken } = session.tokens ?? {};
    // Nothing can renew it, so the login ends with its token.
    const over =
      refreshToken === undefined && expiresAt !== undefined && expiresAt <= this.#clock.now();
    if (over) {
      return { session: undefined, cookies: [] };
    }
    if (this.#source instanceof ZitadelStoredSession && this.#renewable(session)) {
      return this.#openStored(this.#source, session, options);
    }
    const { next, unsaved } = await this.#renew(session, options);
    // Another server can have renewed the same cookie, so an old one is not written.
    return unsaved ? { session: next, cookies: [] } : this.#touch(session, next, options);
  }

  /**
   * The cookies that clear a refused session, so that the browser drops them. Only
   * the stored and cookie sources have cookies of their own.
   */
  async #expired(request: Request, options?: ZitadelCallOptions): Promise<readonly string[]> {
    if (
      this.#source instanceof ZitadelCookieSession ||
      this.#source instanceof ZitadelStoredSession
    ) {
      return this.#source.expired(request, options);
    }
    return [];
  }

  /**
   * The session as it is stored, without a renewal. A renewal changes the
   * cookie, so only {@link ZitadelSessions.open} does it.
   */
  load(request: Request, options?: ZitadelCallOptions): Promise<ZitadelUserSession | undefined> {
    return this.#source.load(request, options);
  }

  /**
   * Renews a stored session: read, renew and save under one lock. It goes on
   * when the caller stops waiting, so the new refresh token is never lost.
   */
  async #openStored(
    source: ZitadelStoredSession,
    session: ZitadelUserSession,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelOpenedSession> {
    options?.signal?.throwIfAborted();
    return this.#locker.withLock(
      `zitadel:session:${session.id}`,
      async (lease) => {
        const current = await source.read(session.id);
        if (current === undefined) {
          return { session: undefined, cookies: [] };
        }
        const { next, unsaved } = await this.#renew(current);
        lease.throwIfAborted();
        return unsaved ? { session: next, cookies: [] } : this.#touch(current, next);
      },
      {
        leaseSeconds: this.#leaseSeconds,
        waitSeconds: this.#leaseSeconds,
        signal: options?.signal,
      },
    );
  }

  async #touch(
    session: ZitadelUserSession,
    next: ZitadelUserSession,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelOpenedSession> {
    const stale = this.#clock.now().getTime() - next.lastUsed.getTime() >= 60_000;
    if (next === session && !stale) {
      return { session, cookies: [] };
    }
    const used = next.with({ lastUsed: this.#clock.now() });
    return { session: used, cookies: await this.#source.save(used, options) };
  }

  #renewable(session: ZitadelUserSession): boolean {
    const { expiresAt, refreshToken } = session.tokens;
    return (
      refreshToken !== undefined &&
      expiresAt !== undefined &&
      expiresAt.getTime() - this.#clock.now().getTime() <= 30_000
    );
  }

  save(session: ZitadelUserSession, options?: ZitadelCallOptions): Promise<readonly string[]> {
    return this.#source.save(session, options);
  }

  end(session: ZitadelUserSession, options?: ZitadelCallOptions): Promise<readonly string[]> {
    return this.#source.end(session, options);
  }

  /**
   * The session with the team active.
   *
   * @throws ZitadelAuthError `login_required` with `loginUrl` if the session has
   * no tokens for the team. A team of Zitadel v4 always needs a new login.
   */
  async switchTeam(
    session: ZitadelUserSession,
    team: ZitadelTeamId,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelUserSession> {
    options?.signal?.throwIfAborted();
    if (session.team === team) {
      return session;
    }
    const loginUrl = this.#loginUrl(team, storageOf(session).origin);
    throw new ZitadelAuthError("login_required", { loginUrl });
  }

  async #renew(
    session: ZitadelUserSession,
    options?: ZitadelCallOptions,
  ): Promise<{ readonly next: ZitadelUserSession; readonly unsaved?: boolean }> {
    const { expiresAt, refreshToken } = session.tokens;
    const now = this.#clock.now().getTime();
    if (
      this.#renewer === undefined ||
      expiresAt === undefined ||
      expiresAt.getTime() - now > 30_000
    ) {
      return { next: session };
    }
    if (refreshToken === undefined) {
      const next =
        expiresAt.getTime() > now
          ? session
          : session.with(
              {},
              new ZitadelAuthError("login_required", { loginUrl: this.#loginUrl(session.team) }),
            );
      return { next };
    }
    try {
      const tokens = await this.#renewer.renew(session.tokens, { signal: options?.signal });
      return { next: session.with({ tokens }) };
    } catch (error) {
      // A temporary failure keeps the stored tokens as they are: the old ones are not saved again.
      if (ZitadelAuthError.is(error, "server_unavailable")) {
        return { next: session.with({}, error), unsaved: true };
      }
      if (!ZitadelAuthError.is(error, "renewal_refused")) {
        throw error;
      }
      return { next: await this.#refused(session, expiresAt, error, options), unsaved: true };
    }
  }

  async #refused(
    session: ZitadelUserSession,
    expiresAt: Date,
    error: ZitadelAuthError,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelUserSession> {
    if (this.#source instanceof ZitadelStoredSession) {
      const other = await this.#source.read(session.id, options);
      if (
        other !== undefined &&
        other.tokens.refreshToken?.reveal() !== session.tokens.refreshToken?.reveal()
      ) {
        return other;
      }
      await this.#source.end(session, options);
      throw error;
    }
    // Another server can have renewed the same cookie, so the cookie is never deleted here.
    const late = this.#clock.now().getTime() - expiresAt.getTime() >= 60_000;
    return session.with(
      {},
      late
        ? new ZitadelAuthError("login_required", { loginUrl: this.#loginUrl(session.team) })
        : new ZitadelAuthError("try_again", {}),
    );
  }
}
