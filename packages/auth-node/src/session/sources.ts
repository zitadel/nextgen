import type { ZitadelLifetime } from "../config/config.ts";
import {
  ZitadelAccessToken,
  type ZitadelSealer,
  type ZitadelSecret,
} from "../credential/credential.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import {
  type ZitadelProjectId,
  type ZitadelServerSessionId,
  type ZitadelSessionId,
  type ZitadelUserId,
  isLoopback,
} from "../identifier/identifier.ts";
import { type ZitadelCallOptions, type ZitadelClock, systemClock } from "../port/port.ts";
import { ZitadelMe } from "./me.ts";
import { boundedText } from "../metadata/metadata.ts";
import {
  storageOf,
  ZitadelUserSession,
  encodeSession,
  decodeSession,
  type ZitadelOpenedSession,
  type ZitadelUserSessionSource,
} from "./session.ts";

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
 * A `Set-Cookie` value. A maximum age of 0 clears the cookie, and none keeps it
 * for the browser session.
 *
 * @example
 * ```ts
 * const header = setCookie(name, value, 3600, true);
 * ```
 */
export function setCookie(
  name: string,
  value: string,
  maxAgeSeconds: number | undefined,
  secure: boolean,
): string {
  const age = maxAgeSeconds === undefined ? "" : `; Max-Age=${maxAgeSeconds}`;
  return `${name}=${value}; Path=/${age}; HttpOnly; SameSite=Lax${secure ? "; Secure" : ""}`;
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

function ended(session: ZitadelUserSession, lifetime: ZitadelLifetime, now: Date): boolean {
  return (
    now.getTime() >= session.createdAt.getTime() + lifetime.maxSeconds * 1000 ||
    now.getTime() >= session.lastUsed.getTime() + lifetime.idleSeconds * 1000
  );
}

/**
 * The `Set-Cookie` values that clear a cookie and every one of its chunks.
 *
 * @example
 * ```ts
 * const header = cleared(cookieName(sessionName, true), true);
 * ```
 */
function cleared(name: string, secure: boolean): string[] {
  const out = [setCookie(name, "", 0, secure)];
  // Every part, so that a part of an earlier login cannot come back.
  for (let index = 1; index <= maxChunks; index++) {
    out.push(setCookie(`${name}.${index}`, "", 0, secure));
  }
  return out;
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

  constructor(options: {
    readonly sealer: ZitadelSealer;
    readonly lifetime: ZitadelLifetime;
    readonly clock?: ZitadelClock | undefined;
    /**
     * False only over `http` on a loopback address. Default true.
     */
    readonly secure?: boolean | undefined;
  }) {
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
    const session = await this.#unended(request);
    if (session === undefined || ended(session, this.#lifetime, this.#clock.now())) {
      return undefined;
    }
    Object.assign(storageOf(session), { stored: true });
    return session;
  }

  /**
   * The cookies that clear a session which the request carries but which is past
   * its idle or maximum lifetime. Any other request gets none.
   *
   * @internal
   */
  async expired(request: Request, options?: ZitadelCallOptions): Promise<readonly string[]> {
    options?.signal?.throwIfAborted();
    const session = await this.#unended(request);
    return session !== undefined && ended(session, this.#lifetime, this.#clock.now())
      ? cleared(cookieName(sessionName, this.#secure), this.#secure)
      : [];
  }

  /**
   * The session of the cookies of the request, whatever its lifetime.
   */
  async #unended(request: Request): Promise<ZitadelUserSession | undefined> {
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
    if (session !== undefined) {
      Object.assign(storageOf(session), { chunks });
    }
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
    // A new login cannot know what an earlier one left in the browser, so it clears all.
    const last = storageOf(session).stored ? old : maxChunks;
    for (let index = used + 1; index <= last; index++) {
      out.push(setCookie(`${name}.${index}`, "", 0, this.#secure));
    }
    storageOf(session).chunks = used;
    return out;
  }

  async end(_: ZitadelUserSession, options?: ZitadelCallOptions): Promise<readonly string[]> {
    options?.signal?.throwIfAborted();
    return cleared(cookieName(sessionName, this.#secure), this.#secure);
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

const maxMemoryRecords = 100_000;
const maxMemoryRecordsPerUser = 100;

/**
 * A store and index in memory, for tests and development only. It keeps at most 100 records per user and 100000 in total; when a limit is reached, the oldest record is dropped.
 *
 * @example
 * ```ts
 * const store = new ZitadelMemoryStore();
 * ```
 */
export class ZitadelMemoryStore implements ZitadelUserSessionStore, ZitadelSessionIndex {
  readonly #records = new Map<ZitadelSessionId, ZitadelUserSessionRecord>();
  readonly #byUser = new Map<ZitadelUserId, Set<ZitadelSessionId>>();

  async create(record: ZitadelUserSessionRecord): Promise<void> {
    this.#remove(record.id);
    const owned = this.#byUser.get(record.userId) ?? new Set<ZitadelSessionId>();
    if (owned.size >= maxMemoryRecordsPerUser) {
      const [oldest] = owned;
      if (oldest !== undefined) {
        this.#remove(oldest);
      }
    }
    if (this.#records.size >= maxMemoryRecords) {
      const [oldest] = this.#records.keys();
      if (oldest !== undefined) {
        this.#remove(oldest);
      }
    }
    this.#records.set(record.id, record);
    owned.add(record.id);
    this.#byUser.set(record.userId, owned);
  }

  async read(id: ZitadelSessionId): Promise<ZitadelUserSessionRecord | undefined> {
    return this.#records.get(id);
  }

  async updateIfPresent(record: ZitadelUserSessionRecord): Promise<boolean> {
    const previous = this.#records.get(record.id);
    if (previous === undefined) {
      return false;
    }
    if (previous.userId !== record.userId) {
      this.#remove(record.id);
      await this.create(record);
      return true;
    }
    this.#records.set(record.id, record);
    return true;
  }

  async delete(id: ZitadelSessionId): Promise<void> {
    this.#remove(id);
  }

  async deleteByUser(id: ZitadelUserId): Promise<void> {
    for (const session of [...(this.#byUser.get(id) ?? [])]) {
      this.#remove(session);
    }
  }

  async deleteByServerSession(id: ZitadelServerSessionId): Promise<void> {
    this.#deleteWhere((record) => record.serverSessionId === id);
  }

  #deleteWhere(matches: (record: ZitadelUserSessionRecord) => boolean): void {
    for (const record of [...this.#records.values()]) {
      if (matches(record)) {
        this.#remove(record.id);
      }
    }
  }

  #remove(id: ZitadelSessionId): void {
    const record = this.#records.get(id);
    if (record === undefined) {
      return;
    }
    this.#records.delete(id);
    const owned = this.#byUser.get(record.userId);
    owned?.delete(id);
    if (owned?.size === 0) {
      this.#byUser.delete(record.userId);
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

  constructor(options: {
    readonly sealer: ZitadelSealer;
    readonly lifetime: ZitadelLifetime;
    readonly clock?: ZitadelClock | undefined;
    /**
     * False only over `http` on a loopback address. Default true.
     */
    readonly secure?: boolean | undefined;
    readonly store: ZitadelUserSessionStore;
  }) {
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
    const id = await this.#idOf(request);
    return id === undefined ? undefined : this.read(id, options);
  }

  /**
   * The cookie that clears a session which the request carries but which is past
   * its idle or maximum lifetime. Any other request gets none.
   *
   * @internal
   */
  async expired(request: Request, options?: ZitadelCallOptions): Promise<readonly string[]> {
    const id = await this.#idOf(request);
    const session = id === undefined ? undefined : await this.#unended(id, options);
    return session !== undefined && ended(session, this.#lifetime, this.#clock.now())
      ? [setCookie(cookieName(sessionName, this.#secure), "", 0, this.#secure)]
      : [];
  }

  /**
   * Reads one session again, such as after a refused renewal.
   */
  async read(
    id: ZitadelSessionId,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelUserSession | undefined> {
    const session = await this.#unended(id, options);
    if (session === undefined || ended(session, this.#lifetime, this.#clock.now())) {
      return undefined;
    }
    storageOf(session).stored = true;
    return session;
  }

  async #idOf(request: Request): Promise<ZitadelSessionId | undefined> {
    const value = readCookies(request).get(cookieName(sessionName, this.#secure));
    const id = value === undefined ? undefined : await this.#sealer.open("session-id", value);
    return id === undefined ? undefined : (id as ZitadelSessionId);
  }

  /**
   * The session of the record with the ID, whatever its lifetime.
   */
  async #unended(
    id: ZitadelSessionId,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelUserSession | undefined> {
    const record = await stored(() => this.#store.read(id, options));
    const plain =
      record === undefined ? undefined : await this.#sealer.open("session", record.data);
    const session = plain === undefined ? undefined : decodeSession(plain, this.#clock);
    // The record must belong to the ID, so that a store mix-up ends the session.
    return session === undefined || session.id !== id ? undefined : session;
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

const serverCookie = "zitadel_session";

// The answers of another project are remembered, so that the server is asked
// once for them.
const foreignForMs = 5 * 60_000;
const foreignMax = 1024;

class ForeignTokens {
  readonly #until = new Map<string, number>();

  async knows(token: string, now: Date): Promise<boolean> {
    return now.getTime() < (this.#until.get(await digest(token)) ?? 0);
  }

  async remember(token: string, now: Date): Promise<void> {
    const key = await digest(token);
    for (const [other, until] of this.#until) {
      if (this.#until.size < foreignMax && now.getTime() < until) {
        break;
      }
      this.#until.delete(other);
    }
    this.#until.set(key, now.getTime() + foreignForMs);
  }
}

async function digest(value: string): Promise<string> {
  const hash = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(value));
  return String.fromCharCode(...new Uint8Array(hash));
}

// Any project ID gives a cookie name: every byte outside `A-Za-z0-9_-` is
// percent-encoded.
function escapeName(value: string): string {
  let out = "";
  for (const byte of new TextEncoder().encode(value)) {
    const one = String.fromCharCode(byte);
    out += /[A-Za-z0-9_-]/.test(one) ? one : `%${byte.toString(16).toUpperCase().padStart(2, "0")}`;
  }
  return out;
}

function first(headers: Headers, name: string): string {
  return (headers.get(name) ?? "").split(",", 1)[0]?.trim() ?? "";
}

interface Answer {
  readonly status: number;
  readonly body: string;
}

interface Me {
  readonly session_id?: unknown;
  readonly project_id?: unknown;
  readonly user_id?: unknown;
  readonly expires_at?: unknown;
  readonly user?: {
    readonly identifier?: unknown;
    readonly identifier_property?: unknown;
    readonly display?: unknown;
  };
}

// What the answer of GET sessions/me says about the token.
type Verdict =
  | { readonly kind: "live"; readonly me: Me & { readonly user_id: string } }
  | { readonly kind: "anonymous" | "refused" | "undecided" };

function parsed(body: string): Record<string, unknown> | undefined {
  try {
    const value: unknown = JSON.parse(body);
    return typeof value === "object" && value !== null
      ? (value as Record<string, unknown>)
      : undefined;
  } catch {
    return undefined;
  }
}

const text = (value: unknown): string | undefined =>
  typeof value === "string" && value !== "" ? value : undefined;

// The end of the session, if the answer names a readable one.
function expiry(me: Me): Date | undefined {
  const value = typeof me.expires_at === "string" ? new Date(me.expires_at) : undefined;
  return value === undefined || Number.isNaN(value.getTime()) ? undefined : value;
}

// A header with an algorithm, then two more parts.
function isJwt(token: string): boolean {
  const parts = token.split(".");
  if (parts.length < 3) {
    return false;
  }
  try {
    const header = parsed(atob((parts[0] as string).replaceAll("-", "+").replaceAll("_", "/")));
    return text(header?.alg) !== undefined;
  } catch {
    return false;
  }
}

function json(answer: Answer): unknown {
  if (answer.status < 200 || answer.status > 299) {
    throw new ZitadelAuthError(
      answer.status >= 500 || answer.status === 429 ? "server_unavailable" : "server_refused",
      {},
    );
  }
  try {
    return JSON.parse(answer.body);
  } catch {
    throw new ZitadelAuthError("server_refused", {});
  }
}

/**
 * The values of one {@link ZitadelHostedSession}.
 */
export interface ZitadelHostedSessionOptions {
  readonly projectId: ZitadelProjectId;
  /**
   * The proxy adds it to the call that completes a login, and to no other.
   */
  readonly projectSecret: ZitadelSecret;
  readonly fetch: typeof fetch;
  readonly clock?: ZitadelClock | undefined;
  /**
   * Reads the address of the application, and with it the cookie name, from
   * each request. Use it without a fixed redirect address.
   */
  readonly perRequestOrigin?: boolean | undefined;
  /**
   * Reads the address from `X-Forwarded-Host` and `-Proto`.
   */
  readonly trustForwardedHeaders?: boolean | undefined;
  /**
   * The time limit of each call to ZITADEL. Default 5 000.
   */
  readonly timeoutMs?: number | undefined;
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
  /** @internal */
  readonly projectId: ZitadelProjectId;
  /** @internal */
  readonly projectSecret: ZitadelSecret;
  /** @internal */
  readonly fetch: typeof fetch;
  /** @internal */
  readonly timeoutMs: number;
  /** @internal */
  readonly trustsForwardedHeaders: boolean;
  readonly #options: ZitadelHostedSessionOptions;
  readonly #clock: ZitadelClock;
  #foreign = new ForeignTokens();
  #server: string | undefined;
  #insecure = false;

  /**
   * @throws ZitadelAuthError `config_invalid`
   */
  constructor(options: ZitadelHostedSessionOptions) {
    for (const name of ["projectId", "projectSecret", "fetch"] as const) {
      if (!options[name]) {
        throw new ZitadelAuthError("config_invalid", { field: name });
      }
    }
    this.#options = options;
    this.projectId = options.projectId;
    this.projectSecret = options.projectSecret;
    this.fetch = options.fetch;
    this.timeoutMs = options.timeoutMs ?? 5000;
    this.trustsForwardedHeaders = options.trustForwardedHeaders ?? false;
    this.#clock = options.clock ?? systemClock;
  }

  /**
   * A copy that asks this server. The constructor of `ZitadelAuth` calls it with
   * the issuer. With `insecure` the cookie has no `__Host-` prefix.
   * @internal
   */
  forServer(
    server: string,
    insecure: boolean,
    changes: Partial<ZitadelHostedSessionOptions> = {},
  ): ZitadelHostedSession {
    const copy = new ZitadelHostedSession({ ...this.#options, ...changes });
    copy.#server = server;
    copy.#insecure = insecure;
    copy.#foreign = this.#foreign;
    return copy;
  }

  /**
   * The scheme and host under which the browser reached the application.
   * @internal
   */
  origin(request: Request): URL {
    const url = new URL(request.url);
    let protocol = url.protocol.slice(0, -1);
    let host = url.host;
    if (this.trustsForwardedHeaders) {
      protocol = first(request.headers, "x-forwarded-proto").toLowerCase() || protocol;
      host = first(request.headers, "x-forwarded-host") || host;
    }
    const scheme = protocol === "http" ? "http" : "https";
    return URL.parse(`${scheme}://${host}`) ?? new URL(url.origin);
  }

  /**
   * The names of the cookie of the application and of the cookie of the server,
   * for one request.
   * @internal
   */
  cookies(request?: Request): { readonly own: string; readonly shared: string } {
    const shared = cookieName(serverCookie, this.#secure(request));
    return { own: `${shared}_${escapeName(this.projectId)}`, shared };
  }

  /**
   * The name of the cookie of the application at its fixed address.
   * @internal
   */
  get cookieName(): string {
    return this.cookies().own;
  }

  /**
   * The `Set-Cookie` value of a session cookie of one request.
   * @internal
   */
  cookie(
    request: Request | undefined,
    name: string,
    value: string,
    maxAgeSeconds?: number,
  ): string {
    return setCookie(name, value, maxAgeSeconds, this.#secure(request));
  }

  // False only over plain http on a loopback address.
  #secure(request: Request | undefined): boolean {
    if (this.#options.perRequestOrigin !== true || request === undefined) {
      return !this.#insecure;
    }
    const { protocol, hostname } = this.origin(request);
    return protocol !== "http:" || !isLoopback(hostname);
  }

  /**
   * Asks ZITADEL about the session of the request. It gives a cookie to set
   * when the session is copied from the cookie of the server or when it is
   * refused.
   *
   * @throws ZitadelAuthError `server_unavailable` if nothing could be decided.
   * @internal
   */
  async probe(request: Request, options?: ZitadelCallOptions): Promise<ZitadelOpenedSession> {
    const none = { session: undefined, cookies: [] };
    const jar = readCookies(request);
    const { own, shared } = this.cookies(request);
    const name = jar.get(own) ? own : shared;
    const value = jar.get(name);
    if (!value || (await this.#foreign.knows(value, this.#clock.now()))) {
      return none;
    }
    let token: ZitadelAccessToken;
    try {
      token = ZitadelAccessToken.from(value);
    } catch {
      return none;
    }
    const answer = await this.#call("GET", "sessions/me", value, {}, options);
    const verdict = await this.#judge(value, answer);
    if (verdict.kind === "undecided") {
      throw new ZitadelAuthError("server_unavailable", {});
    }
    if (verdict.kind === "refused") {
      return { session: undefined, cookies: [this.cookie(request, name, "", 0)] };
    }
    if (verdict.kind !== "live") {
      return none;
    }
    const { me } = verdict;
    const now = this.#clock.now();
    const id = String(me.session_id ?? "");
    const session = new ZitadelUserSession(
      {
        id: id as ZitadelSessionId,
        userId: me.user_id as ZitadelUserId,
        serverSessionId: id as ZitadelServerSessionId,
        identifier: text(me.user?.identifier),
        identifierProperty: text(me.user?.identifier_property),
        display: text(me.user?.display),
        tokens: {
          accessToken: token,
          expiresAt: expiry(me),
          refreshToken: undefined,
          idToken: undefined,
          scopes: [],
        },
        createdAt: now,
        lastUsed: now,
      },
      { clock: this.#clock },
    );
    storageOf(session).origin = this.origin(request).origin;
    const cookies = name === shared ? [this.cookie(request, own, value, this.#lifetime(me))] : [];
    return { session, cookies };
  }

  async load(
    request: Request,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelUserSession | undefined> {
    return (await this.probe(request, options)).session;
  }

  /**
   * The cookie of the application for a session that the cookie of the server
   * holds, from the answer of `GET sessions/me`. There is none when the answer
   * signs in no user of this project.
   * @internal
   */
  async copy(
    request: Request,
    token: string,
    status: number,
    body: string,
  ): Promise<string | undefined> {
    const verdict = await this.#judge(token, { status, body });
    return verdict.kind === "live"
      ? this.cookie(request, this.cookies(request).own, token, this.#lifetime(verdict.me))
      : undefined;
  }

  /**
   * Whether the cookie of the server must be cleared when the application signs
   * a user in or out: it holds a session of this project, which a sign-out also
   * ends, or a dead one. A session of another project, and one that the server
   * says nothing about, stays.
   * @internal
   */
  async retire(token: string, signOut: boolean): Promise<boolean> {
    if (isJwt(token)) {
      return false;
    }
    let answer: Answer;
    try {
      answer = await this.#call("GET", "sessions/me", token, {});
    } catch {
      return false;
    }
    if (answer.status === 401) {
      return true;
    }
    if (answer.status === 404 || answer.status === 403) {
      return parsed(answer.body)?.code === "sess.not_found";
    }
    if (answer.status !== 200 || parsed(answer.body)?.project_id !== this.projectId) {
      return false;
    }
    if (signOut) {
      // The browser drops the cookie also when the server does not answer.
      await this.#revoke(token).catch(() => undefined);
    }
    return true;
  }

  /**
   * Ends the session of the request and gives the cookies to clear, also the one
   * of the server when it holds a session of this project. The cookies are
   * cleared also when ZITADEL does not answer.
   * @internal
   */
  async signOut(request: Request, options?: ZitadelCallOptions): Promise<readonly string[]> {
    options?.signal?.throwIfAborted();
    const jar = readCookies(request);
    const { own, shared } = this.cookies(request);
    const out: string[] = [];
    const mine = jar.get(own);
    if (mine) {
      await this.#revoke(mine, options).catch(() => undefined);
      out.push(this.cookie(request, own, "", 0));
    }
    const theirs = jar.get(shared);
    if (theirs && (await this.retire(theirs, true))) {
      out.push(this.cookie(request, shared, "", 0));
    }
    return out;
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
    const token = session.tokens.accessToken?.reveal();
    if (token) {
      await this.#revoke(token, options);
    }
    return [this.cookie(undefined, this.cookieName, "", 0)];
  }

  /**
   * Reads the own data of the user of the session. There is none without a
   * session.
   * @internal
   */
  me(session: ZitadelUserSession | undefined): ZitadelMe | undefined {
    const token = session?.tokens.accessToken?.reveal();
    return token
      ? new ZitadelMe((path, inProject, query) => this.#read(token, path, inProject, query))
      : undefined;
  }

  async #read(
    token: string,
    path: string,
    inProject: boolean,
    query: Readonly<Record<string, string>> | URLSearchParams = {},
  ): Promise<unknown> {
    const values = new URLSearchParams(query as Record<string, string>);
    let base = "api/v1/platform";
    if (inProject) {
      const project = values.get("project_id") || this.projectId;
      values.delete("project_id");
      base = `api/v1/projects/${encodeURIComponent(project)}`;
    }
    const search = values.size > 0 ? `?${values}` : "";
    return json(await this.#send("GET", `${base}/${path}${search}`, token, {}));
  }

  #lifetime(me: Me): number | undefined {
    const end = expiry(me);
    return end && Math.max(1, Math.floor((end.getTime() - this.#clock.now().getTime()) / 1000));
  }

  async #judge(token: string, answer: Answer): Promise<Verdict> {
    const body = parsed(answer.body);
    if (answer.status === 401 || (answer.status === 404 && body?.code === "sess.not_found")) {
      return { kind: "refused" };
    }
    const foreign = answer.status === 403 && body?.code === "sess.project_mismatch";
    if (!foreign && (answer.status !== 200 || body === undefined)) {
      return { kind: "undecided" };
    }
    const me = body as Me;
    if (foreign || me.project_id !== this.projectId) {
      await this.#foreign.remember(token, this.#clock.now());
      return { kind: "anonymous" };
    }
    const end = expiry(me);
    const user = text(me.user_id);
    return user === undefined || (end !== undefined && !(this.#clock.now() < end))
      ? { kind: "anonymous" }
      : { kind: "live", me: { ...me, user_id: user } };
  }

  // Ends a session at ZITADEL. A sign-out needs the CSRF token.
  async #revoke(token: string, options?: ZitadelCallOptions): Promise<void> {
    const csrf = await this.#call("GET", "sessions/me/csrf", token, {}, options);
    if (csrf.status === 401) {
      return;
    }
    const { csrf_token: proof } = json(csrf) as { csrf_token?: unknown };
    const headers = { "x-zitadel-csrf": String(proof) };
    const ended = await this.#call("DELETE", "sessions/me", token, headers, options);
    if (ended.status >= 300 && ended.status !== 401 && ended.status !== 404) {
      throw new ZitadelAuthError("server_refused", {});
    }
  }

  #call(
    method: string,
    path: string,
    token: string,
    headers: Record<string, string>,
    options?: ZitadelCallOptions,
  ): Promise<Answer> {
    const project = encodeURIComponent(this.projectId);
    return this.#send(method, `api/v1/projects/${project}/${path}`, token, headers, options);
  }

  async #send(
    method: string,
    path: string,
    token: string,
    headers: Record<string, string>,
    options?: ZitadelCallOptions,
  ): Promise<Answer> {
    if (this.#server === undefined) {
      throw new ZitadelAuthError("config_invalid", { field: "server" });
    }
    const timeout = AbortSignal.timeout(this.timeoutMs);
    const signal = options?.signal ? AbortSignal.any([options.signal, timeout]) : timeout;
    try {
      const response = await this.fetch(`${this.#server.replace(/\/$/, "")}/${path}`, {
        method,
        headers: { ...headers, cookie: `__Host-${serverCookie}=${token}` },
        redirect: "manual",
        signal,
      });
      return { status: response.status, body: await boundedText(response) };
    } catch (cause) {
      throw new ZitadelAuthError("server_unavailable", {}, { cause });
    }
  }
}
