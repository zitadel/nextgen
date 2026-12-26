import type { ZitadelLifetime } from "../config/config.ts";
import type { ZitadelAccessToken, ZitadelSealer } from "../credential/credential.ts";
import type { ZitadelDialect, ZitadelPrincipal } from "../dialect/dialect.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import type {
  ZitadelResourceUrl,
  ZitadelServerSessionId,
  ZitadelSessionId,
  ZitadelTeamId,
  ZitadelUserId,
  ZitadelProjectId,
} from "../identifier/identifiers.ts";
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
}

const storage = new WeakMap<ZitadelUserSession, Storage>();

function storageOf(session: ZitadelUserSession): Storage {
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

const sessionName = "zitadel-session";
const chunkSize = 4000;
const maxChunks = 9;

/**
 * The cookies of a request. The first of two equal names wins.
 *
 * @example
 * ```ts
 * const cookies = readCookies(request);
 * ```
 */
export function readCookies(request: Request): ReadonlyMap<string, string> {
  const found = new Map<string, string>();
  for (const part of (request.headers.get("cookie") ?? "").split(";")) {
    const at = part.indexOf("=");
    const name = part.slice(0, at).trim();
    if (at > 0 && !found.has(name)) {
      found.set(name, part.slice(at + 1).trim());
    }
  }
  return found;
}

/**
 * The name and attributes of one cookie. Over `http` on a loopback address it
 * has no `__Host-` prefix and no `Secure`.
 *
 * @example
 * ```ts
 * const name = cookieName("session", true);
 * ```
 */
export function cookieName(name: string, secure: boolean): string {
  return secure ? `__Host-${name}` : name;
}

/**
 * A `Set-Cookie` value. A maximum age of 0 clears the cookie.
 *
 * @example
 * ```ts
 * const header = setCookie(name, value, 3600, true);
 * ```
 */
export function setCookie(
  name: string,
  value: string,
  maxAgeSeconds: number,
  secure: boolean,
): string {
  return `${name}=${value}; Path=/; Max-Age=${maxAgeSeconds}; HttpOnly; SameSite=Lax${secure ? "; Secure" : ""}`;
}

/**
 * The response with the cookies added.
 *
 * @example
 * ```ts
 * return withCookies(response, redirect.cookies);
 * ```
 */
export function withCookies(response: Response, cookies: readonly string[]): Response {
  if (cookies.length === 0) {
    return response;
  }
  const headers = new Headers(response.headers);
  for (const cookie of cookies) {
    headers.append("set-cookie", cookie);
  }
  return new Response(response.body, {
    status: response.status,
    statusText: response.statusText,
    headers,
  });
}

/**
 * Where sessions live. `save` and `end` return the cookies to apply.
 */
export interface ZitadelUserSessionSource {
  load(request: Request, options?: ZitadelCallOptions): Promise<ZitadelUserSession | undefined>;

  save(session: ZitadelUserSession, options?: ZitadelCallOptions): Promise<readonly string[]>;

  end(session: ZitadelUserSession, options?: ZitadelCallOptions): Promise<readonly string[]>;
}

interface SourceOptions {
  readonly sealer: ZitadelSealer;
  readonly lifetime: ZitadelLifetime;
  readonly clock?: ZitadelClock | undefined;
  /**
   * False only over `http` on a loopback address. Default true.
   */
  readonly secure?: boolean | undefined;
}

function ended(session: ZitadelUserSession, lifetime: ZitadelLifetime, now: Date): boolean {
  return (
    now.getTime() >= session.createdAt.getTime() + lifetime.maxSeconds * 1000 ||
    now.getTime() >= session.lastUsed.getTime() + lifetime.idleSeconds * 1000
  );
}

function remaining(session: ZitadelUserSession, lifetime: ZitadelLifetime, now: Date): number {
  return Math.max(
    1,
    Math.floor((session.createdAt.getTime() - now.getTime()) / 1000) + lifetime.maxSeconds,
  );
}

/**
 * Keeps the whole session in an encrypted cookie, split into at most nine chunks.
 *
 * @example
 * ```ts
 * const source = new ZitadelCookieSession({ sealer, lifetime });
 * ```
 */
export class ZitadelCookieSession implements ZitadelUserSessionSource {
  readonly #sealer: ZitadelSealer;
  readonly #lifetime: ZitadelLifetime;
  readonly #clock: ZitadelClock;
  readonly #secure: boolean;

  constructor(options: SourceOptions) {
    this.#sealer = options.sealer;
    this.#lifetime = options.lifetime;
    this.#clock = options.clock ?? systemClock;
    this.#secure = options.secure ?? true;
  }

  async load(
    request: Request,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelUserSession | undefined> {
    options?.signal?.throwIfAborted();
    const cookies = readCookies(request);
    const name = cookieName(sessionName, this.#secure);
    let value = cookies.get(name) ?? "";
    let chunks = 0;
    if (value === "") {
      for (let index = 1; index <= maxChunks; index++) {
        const part = cookies.get(`${name}.${index}`);
        if (part === undefined) {
          break;
        }
        value += part;
        chunks = index;
      }
    }
    const plain = value === "" ? undefined : await this.#sealer.open("session", value);
    const session = plain === undefined ? undefined : decodeSession(plain, this.#clock);
    if (session === undefined || ended(session, this.#lifetime, this.#clock.now())) {
      return undefined;
    }
    storageOf(session).chunks = chunks;
    return session;
  }

  async save(
    session: ZitadelUserSession,
    options?: ZitadelCallOptions,
  ): Promise<readonly string[]> {
    options?.signal?.throwIfAborted();
    const value = await this.#sealer.seal("session", encodeSession(session));
    if (value.length > chunkSize * maxChunks) {
      throw new ZitadelAuthError("session_too_large", {});
    }
    const name = cookieName(sessionName, this.#secure);
    const age = remaining(session, this.#lifetime, this.#clock.now());
    const old = storageOf(session).chunks;
    const out: string[] = [];
    let used = 0;
    if (value.length <= chunkSize) {
      out.push(setCookie(name, value, age, this.#secure));
    } else {
      for (; used * chunkSize < value.length; used++) {
        const part = value.slice(used * chunkSize, (used + 1) * chunkSize);
        out.push(setCookie(`${name}.${used + 1}`, part, age, this.#secure));
      }
      out.push(setCookie(name, "", 0, this.#secure));
    }
    for (let index = used + 1; index <= old; index++) {
      out.push(setCookie(`${name}.${index}`, "", 0, this.#secure));
    }
    storageOf(session).chunks = used;
    return out;
  }

  async end(session: ZitadelUserSession, options?: ZitadelCallOptions): Promise<readonly string[]> {
    options?.signal?.throwIfAborted();
    const name = cookieName(sessionName, this.#secure);
    const out = [setCookie(name, "", 0, this.#secure)];
    for (let index = 1; index <= storageOf(session).chunks; index++) {
      out.push(setCookie(`${name}.${index}`, "", 0, this.#secure));
    }
    return out;
  }
}

/**
 * The stored form of a session. The data is sealed, so the store sees no token.
 */
export interface ZitadelUserSessionRecord {
  readonly id: ZitadelSessionId;
  readonly userId: ZitadelUserId;
  readonly serverSessionId?: ZitadelServerSessionId | undefined;
  readonly data: string;
  /**
   * When the store can delete the record.
   */
  readonly expiresAt: Date;
}

/**
 * The own store of the developer.
 */
export interface ZitadelUserSessionStore {
  create(record: ZitadelUserSessionRecord, options?: ZitadelCallOptions): Promise<void>;

  read(
    id: ZitadelSessionId,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelUserSessionRecord | undefined>;

  /**
   * Never creates a deleted session again.
   */
  updateIfPresent(record: ZitadelUserSessionRecord, options?: ZitadelCallOptions): Promise<boolean>;

  delete(id: ZitadelSessionId, options?: ZitadelCallOptions): Promise<void>;
}

/**
 * Finds sessions for back-channel logout.
 */
export interface ZitadelSessionIndex {
  deleteByUser(id: ZitadelUserId, options?: ZitadelCallOptions): Promise<void>;

  deleteByServerSession(id: ZitadelServerSessionId, options?: ZitadelCallOptions): Promise<void>;
}

/**
 * A store and index in memory, for tests and development only.
 *
 * @example
 * ```ts
 * const store = new ZitadelMemoryStore();
 * ```
 */
export class ZitadelMemoryStore implements ZitadelUserSessionStore, ZitadelSessionIndex {
  readonly #records = new Map<ZitadelSessionId, ZitadelUserSessionRecord>();

  async create(record: ZitadelUserSessionRecord): Promise<void> {
    this.#records.set(record.id, record);
  }

  async read(id: ZitadelSessionId): Promise<ZitadelUserSessionRecord | undefined> {
    return this.#records.get(id);
  }

  async updateIfPresent(record: ZitadelUserSessionRecord): Promise<boolean> {
    if (!this.#records.has(record.id)) {
      return false;
    }
    this.#records.set(record.id, record);
    return true;
  }

  async delete(id: ZitadelSessionId): Promise<void> {
    this.#records.delete(id);
  }

  async deleteByUser(id: ZitadelUserId): Promise<void> {
    this.#deleteWhere((record) => record.userId === id);
  }

  async deleteByServerSession(id: ZitadelServerSessionId): Promise<void> {
    this.#deleteWhere((record) => record.serverSessionId === id);
  }

  #deleteWhere(matches: (record: ZitadelUserSessionRecord) => boolean): void {
    for (const [id, record] of this.#records) {
      if (matches(record)) {
        this.#records.delete(id);
      }
    }
  }
}

async function stored<T>(work: () => Promise<T>): Promise<T> {
  try {
    return await work();
  } catch (cause) {
    if (ZitadelAuthError.is(cause)) {
      throw cause;
    }
    throw new ZitadelAuthError("store_unavailable", {}, { cause });
  }
}

/**
 * Keeps sessions in an own store. The cookie holds only the sealed session ID.
 *
 * @example
 * ```ts
 * const source = new ZitadelStoredSession({ store, sealer, lifetime });
 * ```
 */
export class ZitadelStoredSession implements ZitadelUserSessionSource {
  readonly #store: ZitadelUserSessionStore;
  readonly #sealer: ZitadelSealer;
  readonly #lifetime: ZitadelLifetime;
  readonly #clock: ZitadelClock;
  readonly #secure: boolean;

  constructor(options: SourceOptions & { readonly store: ZitadelUserSessionStore }) {
    this.#store = options.store;
    this.#sealer = options.sealer;
    this.#lifetime = options.lifetime;
    this.#clock = options.clock ?? systemClock;
    this.#secure = options.secure ?? true;
  }

  /**
   * The index of the store, if it has one.
   */
  get index(): ZitadelSessionIndex | undefined {
    const store = this.#store as Partial<ZitadelSessionIndex>;
    return typeof store.deleteByUser === "function" &&
      typeof store.deleteByServerSession === "function"
      ? (store as ZitadelSessionIndex)
      : undefined;
  }

  async load(
    request: Request,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelUserSession | undefined> {
    const value = readCookies(request).get(cookieName(sessionName, this.#secure));
    const id = value === undefined ? undefined : await this.#sealer.open("session-id", value);
    return id === undefined ? undefined : this.read(id as ZitadelSessionId, options);
  }

  /**
   * Reads one session again, such as after a refused renewal.
   */
  async read(
    id: ZitadelSessionId,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelUserSession | undefined> {
    const record = await stored(() => this.#store.read(id, options));
    const plain =
      record === undefined ? undefined : await this.#sealer.open("session", record.data);
    const session = plain === undefined ? undefined : decodeSession(plain, this.#clock);
    // The record must belong to the ID, so that a store mix-up ends the session.
    if (
      session === undefined ||
      session.id !== id ||
      ended(session, this.#lifetime, this.#clock.now())
    ) {
      return undefined;
    }
    storageOf(session).stored = true;
    return session;
  }

  async save(
    session: ZitadelUserSession,
    options?: ZitadelCallOptions,
  ): Promise<readonly string[]> {
    const record: ZitadelUserSessionRecord = {
      id: session.id,
      userId: session.userId,
      serverSessionId: session.serverSessionId,
      data: await this.#sealer.seal("session", encodeSession(session)),
      expiresAt: new Date(session.createdAt.getTime() + this.#lifetime.maxSeconds * 1000),
    };
    if (storageOf(session).stored) {
      if (!(await stored(() => this.#store.updateIfPresent(record, options)))) {
        throw new ZitadelAuthError("login_required", { loginUrl: undefined });
      }
    } else {
      await stored(() => this.#store.create(record, options));
      storageOf(session).stored = true;
    }
    const id = await this.#sealer.seal("session-id", session.id);
    const age = remaining(session, this.#lifetime, this.#clock.now());
    return [setCookie(cookieName(sessionName, this.#secure), id, age, this.#secure)];
  }

  async end(session: ZitadelUserSession, options?: ZitadelCallOptions): Promise<readonly string[]> {
    await stored(() => this.#store.delete(session.id, options));
    return [setCookie(cookieName(sessionName, this.#secure), "", 0, this.#secure)];
  }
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
  readonly #loginUrl: (team: ZitadelTeamId | undefined) => URL | undefined;
  readonly #locker: ZitadelLocker;
  readonly #leaseSeconds: number;

  constructor(options: {
    readonly source: ZitadelUserSessionSource;
    readonly renewer?: ZitadelTokenRenewer | undefined;
    readonly clock?: ZitadelClock | undefined;
    /**
     * The address that starts a login, for `login_required`.
     */
    readonly loginUrl?: ((team: ZitadelTeamId | undefined) => URL | undefined) | undefined;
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
   * Loads the session and renews its token when it is about to expire. Apply the
   * returned cookies to the response.
   */
  async open(request: Request, options?: ZitadelCallOptions): Promise<ZitadelOpenedSession> {
    const session = await this.#source.load(request, options);
    if (session === undefined) {
      return { session: undefined, cookies: [] };
    }
    if (this.#source instanceof ZitadelStoredSession && this.#renewable(session)) {
      return this.#openStored(this.#source, session, options);
    }
    const next = await this.#renew(session, options);
    return this.#touch(session, next, options);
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
        const next = await this.#renew(current);
        lease.throwIfAborted();
        return this.#touch(current, next);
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
    throw new ZitadelAuthError("login_required", { loginUrl: this.#loginUrl(team) });
  }

  async #renew(
    session: ZitadelUserSession,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelUserSession> {
    const { expiresAt, refreshToken } = session.tokens;
    const now = this.#clock.now().getTime();
    if (
      this.#renewer === undefined ||
      expiresAt === undefined ||
      expiresAt.getTime() - now > 30_000
    ) {
      return session;
    }
    if (refreshToken === undefined) {
      return expiresAt.getTime() > now
        ? session
        : session.with(
            {},
            new ZitadelAuthError("login_required", { loginUrl: this.#loginUrl(session.team) }),
          );
    }
    try {
      return session.with({
        tokens: await this.#renewer.renew(session.tokens, { signal: options?.signal }),
      });
    } catch (error) {
      if (ZitadelAuthError.is(error, "server_unavailable")) {
        return session.with({}, error);
      }
      if (!ZitadelAuthError.is(error, "renewal_refused")) {
        throw error;
      }
      return this.#refused(session, expiresAt, error, options);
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
