import {
  allowsBearer,
  bindingChallenges,
  checkBinding,
  readToken,
  schemeChecker,
} from "../proof/dpop.ts";
import { ZitadelAttributes } from "../telemetry/telemetry.ts";
import { observe, publishLog, server } from "../telemetry/channel.ts";
import type { ZitadelProofChecker } from "../proof/signature.ts";
import { type ZitadelAuth, warn } from "../auth.ts";
import { type ZitadelAssurance, meetsAssurance } from "../authorize/authorize.ts";
import { ZitadelAccessToken } from "../credential/credential.ts";
import {
  ZitadelPrincipal,
  type ZitadelPrincipalKind,
  type ZitadelTokenVerifier,
} from "../dialect/dialect.ts";
import {
  ZitadelAuthError,
  ZitadelChallenge,
  type ZitadelChallengeFields,
  type ZitadelErrorCode,
} from "../failure/failure.ts";
import { allows, refusal, refuse, type ZitadelRefuse } from "../guard/guard.ts";
import {
  type ZitadelAudience,
  type ZitadelResourceUrl,
  ZitadelRole,
  ZitadelScope,
  isLoopback,
} from "../identifier/identifier.ts";
import type { ZitadelCallOptions } from "../port/port.ts";
import { ZitadelResourceDocument } from "../resource/resource.ts";
import { type Context, type Entry, ListFilter, maxPages, type Rules } from "./filter.ts";
import { listings, type Message, open, parseStrict, record, fold } from "./message.ts";
import { accessKey, parsePolicy, type ZitadelPolicy } from "./policy.ts";
import {
  type ZitadelUrlQuestionState,
  type ZitadelQuestionResult,
  type ZitadelToolCall,
  type ZitadelToolContext,
  type ZitadelUrlAnswer,
  type ZitadelUrlQuestion,
  ZitadelUrlQuestions,
} from "./question.ts";
import { aiCatalog, serverCard, type ZitadelServerCard } from "./card.ts";

/**
 * What the endpoint passes to the SDK about the caller, the `AuthInfo` of the SDK.
 */
export interface ZitadelMcpAuthInfo {
  token: string;
  clientId: string;
  scopes: string[];
  expiresAt?: number;
  extra: Record<string, unknown>;
}

/**
 * The SDK endpoint that the endpoint protects, such as the result of `createMcpHandler`.
 */
export interface ZitadelMcpHandler {
  fetch(
    request: Request,
    options?: { authInfo?: ZitadelMcpAuthInfo; parsedBody?: unknown },
  ): Promise<Response>;
}

/**
 * The options of one {@link ZitadelMcpEndpoint}.
 */
export interface ZitadelMcpEndpointOptions {
  /**
   * The public address of the MCP endpoint.
   */
  readonly resourceUrl: ZitadelResourceUrl;
  /**
   * Default: `<origin>/.well-known/oauth-protected-resource<path>`.
   */
  readonly metadataUrl?: string | undefined;
  readonly verifier?: ZitadelTokenVerifier | undefined;
  /**
   * Default: `resourceUrl`. On Zitadel v4 set it to the project ID.
   */
  readonly audiences?: readonly ZitadelAudience[] | undefined;
  /**
   * Every call with a token needs them.
   */
  readonly scopes?: readonly ZitadelScope[] | undefined;
  /**
   * Default: users only.
   */
  readonly callers?: readonly ZitadelPrincipalKind[] | undefined;
  /**
   * Default 1 MiB, from 64 KiB to 16 MiB.
   */
  readonly bodyLimit?: number | undefined;
  /**
   * The `Host` values that the endpoint serves. Default: the host of `resourceUrl`.
   */
  readonly hosts?: readonly string[] | undefined;
  /**
   * The `Origin` values of browsers that the endpoint serves, next to the origin of
   * `resourceUrl`. A request without `Origin` is not from a browser page.
   */
  readonly origins?: readonly string[] | undefined;
  /**
   * The `https` origins, besides the one of the login server, whose consent pages
   * `askConsent` may link to. Default: none.
   */
  readonly consentOrigins?: readonly string[] | undefined;
  /**
   * Whether a caller without a token can connect, list the entries that have no
   * rule or are visible to everyone, and read and end a session
   * that was opened without a token. Default true. At most 1,000 such sessions
   * are open at a time. One more closes the least recently used one, which
   * then gets 404.
   */
  readonly anonymousListing?: boolean | undefined;
  /**
   * Lists every entry to every caller who can list, also one that the caller
   * cannot call. A rule can override it per entry. Default false. It never lets
   * a call pass.
   */
  readonly visibleToEveryone?: boolean | undefined;
  /**
   * Read the rules on every request, for a server whose tools differ per caller.
   */
  readonly rulesPerRequest?: boolean | undefined;
  readonly mfaAcrValues?: readonly string[] | undefined;
  /**
   * Every checker must pass, for each call with a token.
   */
  readonly proofs?: readonly ZitadelProofChecker[] | undefined;
}

// The most resources that one subscription can name. Each one is checked as its own message.
const maxSubscriptions = 19;
// What a browser needs of an answer, and what it can send.
const exposedHeaders = "Mcp-Session-Id, WWW-Authenticate, DPoP-Nonce";
const preflightHeaders: Readonly<Record<string, string>> = {
  "access-control-allow-methods": "GET, POST, DELETE",
  "access-control-allow-headers":
    "Authorization, Content-Type, Accept, DPoP, Last-Event-ID, Mcp-Session-Id, " +
    "Mcp-Protocol-Version, Mcp-Method, Mcp-Name",
  "access-control-max-age": "600",
};
// A header for one argument of a tool. Its name is only known from the request.
const parameterHeader = /^mcp-param-[!#$%&'*+.^_`|~0-9a-z-]+$/i;
const sessionSeconds = 24 * 60 * 60;
// The most sessions without a token, and how long an unused one counts.
const maxAnonymous = 1000;
const idleSeconds = 30 * 60;
// An unknown name reads the rules again at most this often.
const relistMillis = 1000;
const maxSessionRules = 100;
const modernProtocol = "2026-07-28";

/**
 * Whether a key differs from a known name only in its letter case. A handler
 * that reads without case would take it, and the endpoint would not.
 */
function misspelled(value: unknown, names: readonly string[]): boolean {
  if (typeof value !== "object" || value === null) {
    return false;
  }
  return Object.entries(value).some(
    ([key, item]) =>
      (!Array.isArray(value) &&
        !names.includes(key) &&
        names.some((name) => fold(name) === fold(key))) ||
      misspelled(item, names),
  );
}

/**
 * The names of the properties that a schema declares, at any depth.
 */
function properties(schema: unknown): readonly string[] {
  if (typeof schema !== "object" || schema === null) {
    return [];
  }
  const declared = Object.keys(record(record(schema).properties));
  return [...declared, ...Object.values(schema).flatMap(properties)];
}

/**
 * Whether a handler reads an address as it is written: no dot or empty
 * segments, no backslash, fragment or control character, no needless or
 * separator encoding, a lower case scheme and, for a web address, a lower case
 * host.
 */
function readAsWritten(address: string): boolean {
  const url = URL.parse(address);
  if (url === null || /[\p{Cc}\\#]/u.test(address)) {
    return false;
  }
  const scheme = url.protocol.slice(0, -1);
  let rest = address.slice(scheme.length + 1);
  if (!address.startsWith(`${scheme}:`)) {
    return false;
  }
  if (rest.startsWith("//")) {
    const host = /^\/\/([^/?]*)/.exec(rest)?.[1] ?? "";
    // In other schemes the host is an identifier, whose letter case counts.
    if (["http", "https", "ws", "wss", "file"].includes(scheme) && host !== host.toLowerCase()) {
      return false;
    }
    rest = rest.slice(2 + host.length);
  }
  for (let at = address.indexOf("%"); at >= 0; at = address.indexOf("%", at + 1)) {
    const hex = address.slice(at + 1, at + 3);
    const code = /^[0-9A-Fa-f]{2}$/.test(hex) ? Number.parseInt(hex, 16) : 0;
    if (code < 0x20 || code === 0x7f || /[/\\%\-._~0-9A-Za-z]/.test(String.fromCharCode(code))) {
      return false;
    }
  }
  const segments = (rest.split("?")[0] as string).split("/");
  return segments.every(
    (segment, at) =>
      segment !== "." &&
      segment !== ".." &&
      (segment !== "" || at === 0 || at === segments.length - 1),
  );
}

/**
 * An address in one form for all its spellings: decoded, without its query,
 * and without empty and dot segments, also where the host is one.
 */
function bare(address: string): string {
  // A user before the host names the same resource.
  const href = (URL.parse(address)?.href ?? address).replace(/^([^:/?#]+:\/\/)[^/?#]*@/, "$1");
  let path = href.split("?")[0] as string;
  try {
    path = decodeURIComponent(path);
  } catch {
    // It stays as it is written.
  }
  const colon = path.indexOf(":") + 1;
  const segments = path
    .slice(colon)
    .split("/")
    .filter((segment) => segment !== "" && segment !== "." && segment !== "..");
  // So does a host with a trailing dot.
  if (path.slice(colon).startsWith("//") && segments[0] !== undefined) {
    segments[0] = segments[0].replace(/\.*(?::(?=$))?$/, "").replace(/\.+(?=:\d+$)/, "");
  }
  return `${path.slice(0, colon)}${segments.join("/")}`;
}

/**
 * The body, or `undefined` if it is larger than the limit.
 */
async function readLimited(
  request: Request,
  limit: number,
): Promise<Uint8Array<ArrayBuffer> | undefined> {
  const chunks: Uint8Array[] = [];
  let size = 0;
  for await (const chunk of request.body ?? []) {
    size += chunk.byteLength;
    if (size > limit) {
      return undefined;
    }
    chunks.push(chunk);
  }
  const body = new Uint8Array(size);
  let at = 0;
  for (const chunk of chunks) {
    body.set(chunk, at);
    at += chunk.byteLength;
  }
  return body;
}

/**
 * The caller that the endpoint checked, or `undefined` for a call without a token.
 *
 * @example
 * ```ts
 * const principal = caller(ctx);
 * ```
 */
export function caller(context: {
  readonly http?:
    | {
        readonly authInfo?:
          | { readonly extra?: Readonly<Record<string, unknown>> | undefined }
          | undefined;
      }
    | undefined;
}): ZitadelPrincipal | undefined {
  const principal = context.http?.authInfo?.extra?.principal;
  return principal instanceof ZitadelPrincipal ? principal : undefined;
}

/**
 * Checks every MCP request before the SDK runs it, and serves the metadata of
 * the MCP server, RFC 9728.
 *
 * @example
 * ```ts
 * export default new ZitadelMcpEndpoint(auth, createMcpHandler(createServer), {
 *   resourceUrl: ZitadelResourceUrl.from("https://mcp.example.com/mcp"),
 * });
 * ```
 */
export class ZitadelMcpEndpoint {
  readonly #auth: ZitadelAuth;
  readonly #handler: ZitadelMcpHandler;
  readonly #options: ZitadelMcpEndpointOptions;
  readonly #resource: URL;
  readonly #metadataUrl: string;
  readonly #bodyLimit: number;
  readonly #hosts: ReadonlySet<string>;
  readonly #callers: readonly ZitadelPrincipalKind[];
  readonly #origins: ReadonlySet<string>;
  readonly #questions: ZitadelUrlQuestions;
  readonly #lists: ListFilter;
  #rules: Promise<Rules> | undefined;
  readonly #refusals = new WeakMap<Response, ZitadelErrorCode>();
  // The sessions that were opened without a token, and when each was last used.
  readonly #anonymous = new Map<string, { readonly session: string; seen: number }>();
  #relisted = Number.NEGATIVE_INFINITY;
  // What ends the streams that were opened without a token, by session.
  readonly #streams = new Map<string, Set<() => void>>();
  // The rules of a server that lists them only inside a session.
  readonly #sessions = new Map<
    string,
    { readonly owner: string; readonly rules: Promise<Rules> }
  >();

  /**
   * @throws ZitadelAuthError `config_invalid`
   */
  constructor(auth: ZitadelAuth, handler: ZitadelMcpHandler, options: ZitadelMcpEndpointOptions) {
    const invalid = (field: string) => new ZitadelAuthError("config_invalid", { field });
    const resource = URL.parse(options.resourceUrl);
    const local = resource !== null && isLoopback(resource.hostname);
    if (resource === null || (resource.protocol !== "https:" && !local)) {
      throw invalid("resourceUrl");
    }
    const metadataUrl =
      options.metadataUrl ??
      new ZitadelResourceDocument({ resource: options.resourceUrl, issuers: [] }).url;
    if (URL.parse(metadataUrl)?.origin !== resource.origin) {
      throw invalid("metadataUrl");
    }
    const limit = options.bodyLimit ?? 1024 * 1024;
    if (limit < 64 * 1024 || limit > 16 * 1024 * 1024) {
      throw invalid("bodyLimit");
    }
    if (options.callers?.length === 0) {
      throw invalid("callers");
    }
    const proofs = options.proofs ?? [];
    // Without bearer tokens nothing is served to a caller without one.
    if (
      schemeChecker(proofs) !== undefined &&
      !allowsBearer(proofs) &&
      (options.anonymousListing ?? true)
    ) {
      throw invalid("anonymousListing");
    }
    if (options.audiences?.some((audience) => String(audience) !== String(options.resourceUrl))) {
      // Every token for a shared audience works at each server that accepts it.
      warn(invalid("audiences"));
    }
    if (![undefined, true, false].includes(options.visibleToEveryone)) {
      throw invalid("visibleToEveryone");
    }
    const origins = [resource.origin, ...(options.origins ?? [])].map(
      (one) => URL.parse(one)?.origin,
    );
    if (origins.some((one) => one === undefined || one === "null")) {
      throw invalid("origins");
    }
    this.#origins = new Set(origins as string[]);
    this.#resource = resource;
    this.#auth = auth;
    this.#handler = handler;
    this.#options = options;
    this.#metadataUrl = metadataUrl;
    this.#bodyLimit = limit;
    this.#hosts = new Set((options.hosts ?? [resource.host]).map((host) => this.#hostOf(host)));
    this.#callers = options.callers ?? ["user"];
    this.#questions = new ZitadelUrlQuestions(auth, options.resourceUrl, options.consentOrigins);
    this.#lists = new ListFilter({
      visibleToEveryone: options.visibleToEveryone,
      changed: () => {
        this.#rules = undefined;
        this.#sessions.clear();
      },
      load: (as, context) => this.#load(as, context),
      call: (method, params, as, context) => this.#call(method, params, as, context),
      mayCall: (meta, principal, list) => this.#mayCall(meta, principal, list),
    });
  }

  /**
   * The handler of the card of this server, for the path of the endpoint plus
   * `/server-card`.
   *
   * @throws ZitadelAuthError `config_invalid`
   * @example
   * ```ts
   * const handle = endpoint.serverCard({ name: "com.example/todos", version: "1.0.0", description: "Todos." });
   * ```
   */
  serverCard(card: ZitadelServerCard): (request: Request) => Promise<Response> {
    return serverCard(this.#options.resourceUrl, card);
  }

  /**
   * The handler of `/.well-known/ai-catalog.json`. Without cards it lists the
   * card of this server.
   *
   * @example
   * ```ts
   * const handle = endpoint.aiCatalog();
   * ```
   */
  aiCatalog(cards?: readonly URL[]): (request: Request) => Promise<Response> {
    const own = new URL(this.#options.resourceUrl);
    own.pathname = `${own.pathname.replace(/\/$/, "")}/server-card`;
    return aiCatalog(cards ?? [own]);
  }

  /**
   * Asks the caller of a tool to open a page of the MCP server.
   *
   * @throws ZitadelAuthError `login_required` or `config_invalid`.
   * @example
   * ```ts
   * const question = await endpoint.askUrl(ctx, { path: "/connect", message: "Connect first." });
   * ```
   */
  askUrl(
    context: ZitadelToolContext,
    question: ZitadelUrlQuestion,
  ): Promise<ZitadelUrlQuestionState> {
    return this.#questions.ask(context, question);
  }

  /**
   * The question that the page request at the path of a question carries.
   *
   * @throws ZitadelAuthError `callback_invalid`, `login_required` or `permission_missing`.
   * @example
   * ```ts
   * await (await endpoint.urlAnswer(request)).complete();
   * ```
   */
  urlAnswer(request: Request, options?: ZitadelCallOptions): Promise<ZitadelUrlAnswer> {
    return this.#questions.answer(request, options);
  }

  /**
   * Asks the caller of a tool to give consent on the page that a `consent_required`
   * error names. It offers the link in URL mode, and a text without a link to a
   * client that cannot open one.
   *
   * @throws ZitadelAuthError `login_required` or `server_refused`. Rethrows an error without a consent link.
   * @example
   * ```ts
   * return endpoint.askConsent(ctx, error);
   * ```
   */
  askConsent(context: ZitadelToolContext, error: ZitadelAuthError): Promise<ZitadelQuestionResult> {
    return this.#questions.consent(context, error);
  }

  /**
   * The metadata document, for a router that routes by path.
   */
  readonly metadata = async (): Promise<Response> =>
    new ZitadelResourceDocument({
      resource: this.#options.resourceUrl,
      issuers: [this.#auth.issuer],
      scopes: (await this.#scopes()).map((scope) => ZitadelScope.from(scope)),
      proofs: this.#options.proofs,
    }).toResponse();

  /**
   * The scopes of the endpoint and of all rules. A server whose rules cannot be
   * read has only those of the endpoint.
   */
  async #scopes(): Promise<string[]> {
    const rules = await this.#load(undefined).catch(() => undefined);
    const scopes = new Set((this.#options.scopes ?? []).map(String));
    for (const entry of [rules?.tools, rules?.prompts, rules?.resources].flat()) {
      for (const scope of (record(record(entry?.meta)[accessKey]).scopes as
        | unknown[]
        | undefined) ?? []) {
        scopes.add(String(scope));
      }
    }
    return [...scopes];
  }

  /**
   * Every 401 says which scopes a new login can ask for. A refusal that knows
   * the scopes of its entry has them already.
   */
  async #withScopes(response: Response): Promise<Response> {
    const challenge = response.headers.get("www-authenticate");
    if (response.status !== 401 || challenge === null || challenge.includes('scope="')) {
      return response;
    }
    const scopes = await this.#scopes();
    if (scopes.length > 0) {
      response.headers.set(
        "www-authenticate",
        challenge.replaceAll(
          "resource_metadata=",
          `scope="${scopes.join(" ")}", resource_metadata=`,
        ),
      );
    }
    return response;
  }

  readonly fetch = async (request: Request): Promise<Response> =>
    this.#shared(request, await this.#withScopes(await this.#serve(request)));

  /**
   * Lets the page of an allowed origin read the answer.
   */
  #shared(request: Request, response: Response): Response {
    const origin = request.headers.get("origin");
    // The metadata document is open to every origin.
    if (
      origin === null ||
      !this.#allowsOrigin(origin) ||
      new URL(request.url).pathname === new URL(this.#metadataUrl).pathname
    ) {
      return response;
    }
    const shared = new Response(response.body, response);
    shared.headers.set("access-control-allow-origin", origin);
    shared.headers.set("access-control-expose-headers", exposedHeaders);
    shared.headers.append("vary", "Origin");
    return shared;
  }

  /**
   * A browser leaves out a default port, other callers can write it.
   */
  #allowsOrigin(header: string): boolean {
    // Only scheme, host and port: a user or a path makes it no origin.
    const bare = /^[a-z][a-z0-9+.-]*:\/\/[^/?#@\\]+$/i.test(header);
    const origin = bare ? URL.parse(header)?.origin : undefined;
    return origin !== undefined && this.#origins.has(origin);
  }

  #hostOf(host: string): string {
    const port = this.#resource.protocol === "https:" ? ":443" : ":80";
    const lower = host.toLowerCase();
    return lower.endsWith(port) ? lower.slice(0, -port.length) : lower;
  }

  async #serve(request: Request): Promise<Response> {
    const url = new URL(request.url);
    if (request.method === "GET" && url.pathname === new URL(this.#metadataUrl).pathname) {
      return this.metadata();
    }
    const host = request.headers.get("host") ?? url.host;
    if (!this.#hosts.has(this.#hostOf(host))) {
      return new Response(null, { status: 421 });
    }
    const origin = request.headers.get("origin");
    if (origin !== null && !this.#allowsOrigin(origin)) {
      return new Response(null, { status: 403 });
    }
    // A browser sends no token with a preflight.
    if (
      origin !== null &&
      request.method === "OPTIONS" &&
      request.headers.has("access-control-request-method")
    ) {
      return new Response(null, { status: 204, headers: preflight(request) });
    }
    let body: Uint8Array<ArrayBuffer> | undefined;
    let parsed: unknown;
    if (request.method === "POST") {
      body = await readLimited(request, this.#bodyLimit);
      if (body === undefined) {
        return new Response(null, { status: 413 });
      }
      try {
        parsed = parseStrict(new TextDecoder("utf-8", { fatal: true }).decode(body));
      } catch {
        return new Response(null, { status: 400 });
      }
    }
    const { method } = record(parsed);
    // What the checks of the proof add to every answer, such as a new nonce.
    const added = new Headers();
    const answered = (response: Response): Response => {
      if ([...added.keys()].length === 0) {
        return response;
      }
      const out = new Response(response.body, response);
      added.forEach((value, name) => void out.headers.append(name, value));
      return out;
    };
    if (method !== "tools/call") {
      return answered(await this.#handle(request, url, body, parsed, {}, added));
    }
    // A refused call has a span too, with its reason. The tool is only named
    // when the server knows it, because any other name is free text.
    const attributes = {
      [ZitadelAttributes.mcpMethod]: method,
      ...server(this.#auth.issuer),
    };
    return observe(ZitadelAttributes.spanMcpCall, attributes, async (published) => {
      const response = await this.#handle(request, url, body, parsed, published, added);
      const code =
        this.#refusals.get(response) ??
        (response.status >= 500
          ? "server_unavailable"
          : response.status >= 400
            ? "token_invalid"
            : undefined);
      if (code !== undefined) {
        throw new Refused(code, response);
      }
      return response;
    })
      .catch((error: unknown) => {
        if (error instanceof Refused) {
          return error.response;
        }
        throw error;
      })
      .then(answered);
  }

  async #handle(
    request: Request,
    url: URL,
    body: Uint8Array<ArrayBuffer> | undefined,
    message: unknown,
    attributes: Record<string, unknown>,
    added: Headers,
  ): Promise<Response> {
    let parsed = message;
    const sent = readToken(request);
    const { scheme, token } = sent;
    if (sent.invalid) {
      return this.#refuse(400, "token_invalid", { error: "invalid_request" }, scheme);
    }
    let principal: ZitadelPrincipal | undefined;
    if (token !== undefined) {
      try {
        principal = await this.#verify(token, request.signal);
      } catch (error) {
        if (!ZitadelAuthError.is(error)) {
          throw error;
        }
        return error.temporary
          ? this.#response(refuse(503, error.code, { headers: { "retry-after": "5" } }), error.code)
          : this.#refuse(401, error.code, { error: "invalid_token" }, scheme);
      }
      const refused = await this.#checkProofs(request, url, body, scheme, principal, added);
      if (refused !== undefined) {
        return refused;
      }
    } else if (request.headers.get("authorization")) {
      // Another scheme is no token, and no call without one either.
      return this.#refuse(401, "login_required");
    }
    const session = request.headers.get("mcp-session-id");
    const calls = new Map<unknown, ZitadelToolCall>();
    let context: Context | undefined;
    const version = request.headers.get("mcp-protocol-version");
    if (request.method === "POST") {
      // MCP has no batches, and one rule check for many messages invites mistakes.
      if (Array.isArray(parsed)) {
        return new Response(null, { status: 400 });
      }
      // The endpoint reads all pages itself, so a client has no cursor to send. A
      // guessed one could still ask about hidden names.
      const { method, params } = record(parsed);
      if (Object.hasOwn(listings, String(method)) && record(params).cursor !== undefined) {
        const { cursor: _dropped, ...rest } = record(params);
        parsed = { ...record(parsed), params: rest };
        body = new TextEncoder().encode(JSON.stringify(parsed));
      }
      const messages = [parsed];
      const caller = principal && authInfo(principal, token as string);
      // The rules can be read in the session, but only in one that is owned.
      const stranger =
        session === null ? undefined : await this.#checkSession(session, principal, request.signal);
      if (session !== null && stranger === undefined) {
        context = { session, version, owner: ownerOf(principal) };
      }
      for (const one of messages) {
        const { id, method, params } = record(one);
        if (method === "tools/call") {
          const { name, arguments: args } = record(params);
          calls.set(id, { name, arguments: args });
        }
        const targets = subscribed(record(one));
        if (targets === undefined) {
          return new Response(null, { status: 400 });
        }
        for (const message of targets) {
          const refused = await this.#check(message, principal, caller, context, scheme);
          if (refused !== undefined) {
            // A client must learn that its session is gone, so that it starts
            // a new one. Without the session the rules can be unreadable.
            return refused.status === 503 ? (stranger ?? refused) : refused;
          }
        }
      }
      if (stranger !== undefined) {
        return stranger;
      }
    } else if (
      // A GET reads the stream of a session and a DELETE ends it. Neither needs
      // a token for a session that was opened without one.
      principal === undefined &&
      !(
        (this.#options.anonymousListing ?? true) &&
        (request.method === "GET" || request.method === "DELETE")
      )
    ) {
      return this.#refuse(401, "login_required");
    } else {
      const refused =
        principal === undefined ? undefined : await this.#checkCaller(principal, scheme);
      if (refused !== undefined) {
        return refused;
      }
      const stranger =
        session === null ? undefined : await this.#checkSession(session, principal, request.signal);
      if (stranger !== undefined) {
        return stranger;
      }
      context = session === null ? undefined : { session, version, owner: ownerOf(principal) };
    }
    const headers = new Headers(request.headers);
    // The SDK reads the Bearer scheme only, and the proof is already checked.
    if (scheme === "DPoP") {
      headers.set("authorization", `Bearer ${token as string}`);
    }
    const forwarded = new Request(request.url, {
      method: request.method,
      headers,
      signal: request.signal,
      ...(body !== undefined && { body }),
    });
    const run = () =>
      this.#handler.fetch(forwarded, {
        ...(principal !== undefined && {
          authInfo: authInfo(principal, token as string, calls),
        }),
        ...(parsed !== undefined && { parsedBody: parsed }),
      });
    const [call] = calls.values();
    if (call !== undefined) {
      attributes[ZitadelAttributes.mcpTool] = call.name;
    }
    let answer = await run();
    if (request.method === "GET" && principal === undefined && session !== null && answer.ok) {
      answer = await this.#endWhenClaimed(await this.#sessionKey(session), answer);
    }
    if (request.method === "DELETE" && session !== null && answer.ok) {
      this.#anonymous.delete(await this.#sessionKey(session));
    }
    const made = answer.headers.get("mcp-session-id");
    if (made !== null && made !== session) {
      const refused = await this.#bindSession(made, principal);
      if (refused !== undefined) {
        await answer.body?.cancel();
        return refused;
      }
    }
    const method = String(record(parsed).method ?? "");
    return this.#lists.filtered(answer, {
      listing: Object.hasOwn(listings, method) ? listings[method] : undefined,
      principal,
      listAs: principal && authInfo(principal, token as string),
      context,
      id: record(parsed).id,
    });
  }

  async #sessionKey(session: string): Promise<string> {
    const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(session));
    const hex = Array.from(new Uint8Array(digest), (byte) => byte.toString(16).padStart(2, "0"));
    return `zitadel:mcp:session:${hex.join("")}`;
  }

  /**
   * A session that was opened without a token goes to the first caller with one,
   * so that a client can log in without a new session. After that it never
   * changes its owner. Anybody else learns nothing about it, so the answer is
   * the one for an unknown session.
   */
  async #checkSession(
    session: string,
    principal: ZitadelPrincipal | undefined,
    signal: AbortSignal,
  ): Promise<Response | undefined> {
    const mine = ownerOf(principal);
    const unknown = () => this.#refused(new Response(null, { status: 404 }), "permission_missing");
    try {
      const key = await this.#sessionKey(session);
      const { cache, locker } = this.#auth.services;
      const owner = await cache.get(key);
      if (owner === mine && principal !== undefined) {
        this.#anonymous.delete(key);
        return this.#bindSession(session, principal);
      }
      if (owner !== "anonymous") {
        return unknown();
      }
      const refused = principal === undefined ? undefined : await this.#checkCaller(principal);
      if (refused !== undefined && refused.status !== 403) {
        return refused;
      }
      return await locker.withLock(
        key,
        async (lease) => {
          const now = await cache.get(key);
          if (now !== "anonymous" && now !== mine) {
            return unknown();
          }
          if (refused === undefined) {
            await cache.put(key, mine, sessionSeconds, { signal: lease });
            if (principal !== undefined) {
              this.#anonymous.delete(key);
              this.#endStreams(key);
            } else {
              const known = this.#anonymous.get(key);
              if (known !== undefined) {
                known.seen = this.#auth.services.clock.now().getTime();
              }
            }
          }
          return undefined;
        },
        { leaseSeconds: 10, waitSeconds: 5, signal },
      );
    } catch (error) {
      warn(error);
      return this.#unavailable();
    }
  }

  /**
   * A stream that was opened without a token ends when its session gets an
   * owner, so that whoever opened it reads nothing of that caller.
   */
  async #endWhenClaimed(key: string, answer: Response): Promise<Response> {
    if (answer.body === null) {
      return answer;
    }
    const reader = (answer.body as ReadableStream<Uint8Array>).getReader();
    const streams = this.#streams;
    let open = true;
    let end = (): void => {};
    const close = () => {
      open = false;
      const ends = streams.get(key);
      ends?.delete(end);
      if (ends?.size === 0) {
        streams.delete(key);
      }
    };
    const body = new ReadableStream<Uint8Array>({
      start: (controller) => {
        end = () => {
          close();
          controller.close();
          void reader.cancel().catch(warn);
        };
        streams.set(key, (streams.get(key) ?? new Set()).add(end));
      },
      pull: async (controller) => {
        const { done, value } = await reader.read();
        if (!open) {
          return;
        }
        if (done) {
          close();
          controller.close();
        } else {
          controller.enqueue(value);
        }
      },
      cancel: async (reason) => {
        close();
        await reader.cancel(reason);
      },
    });
    // A claim may have come between the check of the session and here.
    try {
      if ((await this.#auth.services.cache.get(key)) !== "anonymous") {
        end();
      }
    } catch (error) {
      warn(error);
      end();
    }
    return new Response(body, answer);
  }

  #endStreams(key: string): void {
    for (const end of this.#streams.get(key) ?? []) {
      end();
    }
  }

  async #bindSession(
    session: string,
    principal: ZitadelPrincipal | undefined,
  ): Promise<Response | undefined> {
    try {
      const key = await this.#sessionKey(session);
      await this.#auth.services.cache.put(key, ownerOf(principal), sessionSeconds);
      if (principal === undefined) {
        const evicted = this.#makeRoom(key);
        const seen = this.#auth.services.clock.now().getTime();
        this.#anonymous.set(key, { session, seen });
        if (evicted !== undefined) {
          await this.#close(...evicted);
        }
      }
    } catch (error) {
      warn(error);
      return this.#unavailable();
    }
    return undefined;
  }

  /**
   * Forgets the least recently used session without a token when there is no
   * room for one more, and gives its key and ID. An idle one is closed by the
   * SDK, so it does not count.
   */
  #makeRoom(next: string): readonly [string, string] | undefined {
    const idle = this.#auth.services.clock.now().getTime() - idleSeconds * 1000;
    let oldest: [string, { readonly session: string; seen: number }] | undefined;
    for (const entry of this.#anonymous) {
      if (entry[1].seen < idle) {
        this.#anonymous.delete(entry[0]);
      } else if (oldest === undefined || entry[1].seen < oldest[1].seen) {
        oldest = entry;
      }
    }
    if (oldest === undefined || this.#anonymous.has(next) || this.#anonymous.size < maxAnonymous) {
      return undefined;
    }
    this.#anonymous.delete(oldest[0]);
    return [oldest[0], oldest[1].session];
  }

  /**
   * Closes a session without a token, unless it got an owner on another server.
   * A failure only leaves it to the idle limit of the SDK.
   */
  async #close(key: string, session: string): Promise<void> {
    const { cache, locker } = this.#auth.services;
    try {
      const closed = await locker.withLock(
        key,
        async (lease) => {
          if ((await cache.get(key)) !== "anonymous") {
            return false;
          }
          await cache.put(key, "closed", sessionSeconds, { signal: lease });
          return true;
        },
        { leaseSeconds: 10, waitSeconds: 5 },
      );
      if (!closed) {
        return;
      }
      this.#endStreams(key);
      const answer = await this.#handler.fetch(
        new Request(this.#options.resourceUrl, {
          method: "DELETE",
          headers: { "mcp-session-id": session },
        }),
      );
      await answer.body?.cancel();
    } catch (error) {
      warn(error);
    }
  }

  #unavailable(): Response {
    return this.#response(
      refuse(503, "server_unavailable", { headers: { "retry-after": "5" } }),
      "server_unavailable",
    );
  }

  /**
   * Whether a call of the entry can pass. A missing scope or a weak login stays
   * in the list, because the refusal of the call tells the client how to get it.
   */
  async #mayCall(
    meta: unknown,
    principal: ZitadelPrincipal | undefined,
    list: keyof Rules,
  ): Promise<boolean> {
    const { [accessKey]: value } = record(meta);
    let access: ZitadelPolicy;
    try {
      access = value === undefined ? {} : parsePolicy(value);
    } catch {
      return false;
    }
    if (access.public === true) {
      return true;
    }
    if (principal === undefined || (access.team?.argument !== undefined && list === "resources")) {
      return false;
    }
    const needsTeam = access.team?.required === true || access.team?.argument !== undefined;
    const usable =
      this.#isCaller(access, principal) &&
      !(needsTeam && principal.team === undefined) &&
      // A service has no login, so no new login can help it.
      !(principal.kind === "service" && this.#checkLogin(access, principal, []) !== undefined);
    if (!usable || !(await this.#holdsRoles(access, principal))) {
      return false;
    }
    const granted = [
      ...new Set([...(this.#options.scopes ?? []), ...(access.scopes ?? [])].map(String)),
    ].map((one) => ZitadelScope.from(one));
    const asked = this.#auth.permissions.answersCustom("scope")
      ? granted
      : granted.filter((one) => principal.hasScope(one));
    return allows(this.#auth.permissions, principal, asked);
  }

  /**
   * The roles of a rule, asked of the deciders of the guards. A token without an
   * active team holds no role, whatever a decider says.
   */
  async #holdsRoles(access: ZitadelPolicy, principal: ZitadelPrincipal): Promise<boolean> {
    const roles = (access.roles ?? []).map((role) => ZitadelRole.from(String(role)));
    if (roles.length === 0) {
      return true;
    }
    return principal.team !== undefined && allows(this.#auth.permissions, principal, roles);
  }

  #isCaller(access: ZitadelPolicy, principal: ZitadelPrincipal): boolean {
    return (
      this.#callers.includes(principal.kind) &&
      (access.callers ?? this.#callers).includes(principal.kind)
    );
  }

  /**
   * Forgets the rules when the server says that its lists changed.
   */
  #verify(token: string, signal: AbortSignal): Promise<ZitadelPrincipal> {
    const given = this.#options.audiences ?? [];
    const audiences =
      given.length > 0 ? given : [this.#options.resourceUrl as string as ZitadelAudience];
    return (this.#options.verifier ?? this.#auth.tokenVerifier).verify(
      ZitadelAccessToken.from(token),
      { issuer: this.#auth.config.issuer, audiences: audiences as [ZitadelAudience] },
      { signal },
    );
  }

  #response(refused: ZitadelRefuse, code: ZitadelErrorCode): Response {
    return this.#refused(
      refused.problem?.toResponse(refused.headers) ??
        new Response(null, { status: refused.status, headers: refused.headers }),
      code,
    );
  }

  /**
   * Keeps why the endpoint refuses, for the span of the call.
   */
  #refused(response: Response, code: ZitadelErrorCode): Response {
    publishLog("info", code);
    this.#refusals.set(response, code);
    return response;
  }

  // The binding of the token of a call. A checker sees the public address of
  // the server, wherever the endpoint is mounted.
  async #checkProofs(
    request: Request,
    url: URL,
    body: Uint8Array<ArrayBuffer> | undefined,
    scheme: string,
    principal: ZitadelPrincipal,
    added: Headers,
  ): Promise<Response | undefined> {
    const proofs = this.#options.proofs ?? [];
    const path = schemeChecker(proofs) === undefined ? url.pathname : this.#resource.pathname;
    const seen = new Request(new URL(`${url.origin}${path}${url.search}`), {
      method: request.method,
      headers: request.headers,
      signal: request.signal,
      ...(body !== undefined && { body }),
    });
    const { headers, refusal } = await checkBinding(
      seen,
      this.#options.resourceUrl,
      scheme,
      principal.claims,
      proofs,
    );
    headers.forEach((value, name) => void added.append(name, value));
    if (refusal === undefined) {
      return undefined;
    }
    return refusal.status !== 401
      ? this.#response(
          refuse(refusal.status, refusal.code, { headers: { "retry-after": "5" } }),
          refusal.code,
        )
      : this.#refuse(401, refusal.code, { error: refusal.name }, scheme);
  }

  /**
   * With `bound`, only the DPoP scheme is offered, and it carries the error.
   */
  #refuse(
    status: 400 | 401 | 403 | 500,
    code: ZitadelErrorCode,
    values?: ZitadelChallengeFields,
    scheme = "",
    bound = false,
  ): Response {
    const fields = { ...values, resourceMetadata: this.#metadataUrl };
    let challenge: ZitadelChallenge[] | undefined;
    // A 403 without a reason has no challenge, or a client logs in again in a loop.
    if (status === 401 || values !== undefined) {
      const all = bindingChallenges(fields, scheme, this.#options.proofs ?? []);
      challenge = bound
        ? all
            .filter((one) => one.scheme === "DPoP")
            .map((one) => new ZitadelChallenge({ ...one, ...fields, scheme: "DPoP" }))
        : all;
    }
    // Only a broken rule has a body, the fault is in the server.
    return this.#response(
      refuse(status, code, { challenge, problemDetails: status === 500 }),
      code,
    );
  }

  /**
   * The checks of every call with a token, before any rule.
   */
  async #checkCaller(
    principal: ZitadelPrincipal,
    scheme = "",
    bound = false,
  ): Promise<Response | undefined> {
    if (!this.#callers.includes(principal.kind)) {
      return this.#refuse(403, "permission_missing");
    }
    const scopes = this.#options.scopes ?? [];
    try {
      if (!(await allows(this.#auth.permissions, principal, scopes))) {
        return this.#refuse(
          403,
          "permission_missing",
          { error: "insufficient_scope", scope: scopes.map(String) },
          scheme,
          bound,
        );
      }
    } catch (error) {
      return this.#outage(error);
    }
    return undefined;
  }

  /**
   * A temporary failure of a decider, answered as a guard answers it. Any other
   * error is thrown again.
   */
  #outage(error: unknown): Response {
    if (!ZitadelAuthError.is(error) || !error.temporary) {
      throw error;
    }
    const refused = refusal(error);
    return this.#response(refused, refused.code);
  }

  async #check(
    message: Message,
    principal: ZitadelPrincipal | undefined,
    listAs: ZitadelMcpAuthInfo | undefined,
    context: Context | undefined,
    scheme: string,
  ): Promise<Response | undefined> {
    const method = message.method;
    const params = record(message.params);
    const named = typeof method === "string" ? entryOf(method, params) : undefined;
    if (named === undefined) {
      // A method that the endpoint does not know, and that names an entry, cannot be resolved.
      const unknown =
        typeof method === "string" && !open.has(method) && !method.startsWith("notifications/");
      if (unknown && ["name", "uri", "ref"].some((key) => params[key] !== undefined)) {
        return principal === undefined
          ? this.#refuse(401, "login_required")
          : this.#refuse(403, "permission_missing");
      }
      const anonymous =
        typeof method === "string" &&
        (this.#options.anonymousListing ?? true) &&
        (open.has(method) || method.startsWith("notifications/"));
      if (principal !== undefined) {
        return this.#checkCaller(principal, scheme);
      }
      return anonymous ? undefined : this.#refuse(401, "login_required");
    }
    let rules: Rules;
    let entries: ZitadelPolicy[];
    const names: string[] = [];
    try {
      rules = await this.#load(principal === undefined ? undefined : listAs, context);
      // The SDK can look a URI up in its normal form, so both forms count.
      const forms = typeof named.name === "string" ? [named.name] : [];
      const normal =
        named.list === "resources" && forms[0] !== undefined
          ? URL.parse(forms[0])?.href
          : undefined;
      if (normal !== undefined) {
        forms.push(normal);
      }
      const find = () =>
        rules[named.list].filter((entry) => forms.some((form) => entry.match(form)));
      let matches = find();
      const now = this.#auth.services.clock.now().getTime();
      const stale = now - this.#relisted >= relistMillis;
      if (matches.length === 0 && !this.#options.rulesPerRequest && stale) {
        // The server can have an entry since the rules were read. Anybody can
        // name an unknown entry, so this is limited.
        this.#relisted = now;
        this.#rules = undefined;
        rules = await this.#load(principal === undefined ? undefined : listAs, context);
        matches = find();
      }
      // A completion names a template as text. Every other method is served in the normal form.
      const served = method === "completion/complete" ? undefined : normal;
      // A template can match another spelling of a single resource, whose
      // rule a handler would then not get. A completion names a template.
      const address = named.list === "resources" && method !== "completion/complete";
      const written = address ? forms[0] : undefined;
      const single = rules.resources.flatMap((entry) => entry.address ?? []);
      const disguised =
        written !== undefined &&
        !single.includes(written) &&
        (!readAsWritten(written) || single.some((other) => bare(other) === bare(written)));
      if (
        matches.length === 0 ||
        disguised ||
        (served !== undefined && !matches.some((entry) => entry.match(served)))
      ) {
        return principal === undefined
          ? this.#refuse(401, "login_required")
          : this.#refuse(403, "permission_missing");
      }
      entries = matches.map((entry) => {
        const value = record(entry.meta)[accessKey];
        const access = value === undefined ? {} : parsePolicy(value);
        const team = access.team?.argument;
        names.push(...entry.names, ...(team === undefined ? [] : [team]));
        return access;
      });
    } catch (error) {
      warn(error);
      return ZitadelAuthError.is(error, "config_invalid")
        ? this.#refuse(500, "config_invalid")
        : this.#response(
            refuse(503, "server_unavailable", { headers: { "retry-after": "5" } }),
            "server_unavailable",
          );
    }
    const proofs = this.#options.proofs ?? [];
    // A rule that the proofs of the endpoint cannot serve.
    const unprovable = entries.some(
      (access) =>
        (access.proof === "dpop" && schemeChecker(proofs) === undefined) ||
        (access.public === true && !allowsBearer(proofs)),
    );
    if (principal === undefined && unprovable) {
      const bound = entries.some((access) => access.proof === "dpop");
      return this.#refuse(401, "login_required", undefined, scheme, bound);
    }
    if (unprovable) {
      warn(new ZitadelAuthError("config_invalid", { field: "access" }));
      return this.#refuse(500, "config_invalid");
    }
    try {
      for (const access of entries) {
        const refused = await this.#apply(
          access,
          principal,
          record(params.arguments),
          named.list,
          scheme,
        );
        if (refused !== undefined) {
          return refused;
        }
      }
    } catch (error) {
      return this.#outage(error);
    }
    const takes = method === "tools/call" || method === "prompts/get";
    return takes && misspelled(params.arguments, names)
      ? new Response(null, { status: 400 })
      : undefined;
  }

  /**
   * The rule of one entry, in the order that is the same in all libraries.
   */
  async #apply(
    access: ZitadelPolicy,
    principal: ZitadelPrincipal | undefined,
    args: Message,
    list: keyof Rules,
    scheme: string,
  ): Promise<Response | undefined> {
    if (access.public === true) {
      return principal === undefined ? undefined : this.#checkCaller(principal, scheme);
    }
    const bound = access.proof === "dpop";
    const scopes = [
      ...new Set([
        ...(this.#options.scopes ?? []).map(String),
        ...(access.scopes ?? []).map(String),
      ]),
    ];
    const scope = scopes.join(" ");
    if (principal === undefined) {
      return this.#refuse(
        401,
        "login_required",
        scope === "" ? undefined : { scope: scope.split(" ") },
        scheme,
        bound,
      );
    }
    // A token that reached this point with the DPoP scheme is bound and proven.
    if (bound && scheme !== "DPoP") {
      return this.#refuse(
        401,
        "proof_invalid",
        { error: "invalid_token", ...(scope !== "" && { scope: scope.split(" ") }) },
        scheme,
        true,
      );
    }
    if (!this.#isCaller(access, principal) || !(await this.#holdsRoles(access, principal))) {
      return this.#refuse(403, "permission_missing");
    }
    const team = access.team;
    if (team?.argument !== undefined && list === "resources") {
      return this.#refuse(500, "config_invalid");
    }
    if (
      (team?.required === true && principal.team === undefined) ||
      (team?.argument !== undefined &&
        (principal.team === undefined || args[team.argument] !== principal.team))
    ) {
      return this.#refuse(403, "permission_missing");
    }
    const required = scopes.map((one) => ZitadelScope.from(one));
    if (!(await allows(this.#auth.permissions, principal, required))) {
      return this.#refuse(
        403,
        "permission_missing",
        { error: "insufficient_scope", scope: scope.split(" ") },
        scheme,
        bound,
      );
    }
    return this.#checkLogin(access, principal, scopes, scheme);
  }

  #checkLogin(
    access: ZitadelPolicy,
    principal: ZitadelPrincipal,
    scopes: readonly string[],
    scheme = "",
  ): Response | undefined {
    const login = access.login;
    if (
      login === undefined ||
      (!login.mfa && login.maxAgeSeconds === undefined && !login.acr?.length)
    ) {
      return undefined;
    }
    // A service has no login, so no new login can fix it.
    if (principal.kind === "service") {
      return this.#refuse(403, "permission_missing");
    }
    const mfaAcrValues = this.#options.mfaAcrValues ?? this.#auth.options.mfaAcrValues ?? ["mfa"];
    const assurance: ZitadelAssurance = {
      mfa: login.mfa,
      maxAgeSeconds: login.maxAgeSeconds,
      acr: login.acr,
    };
    const rules = {
      now: this.#auth.services.clock.now(),
      leewaySeconds: this.#auth.config.leewaySeconds ?? 60,
      mfaAcrValues,
    };
    if (meetsAssurance(assurance, principal, rules)) {
      return undefined;
    }
    const acr = login.acr?.length ? login.acr : login.mfa ? mfaAcrValues : [];
    return this.#refuse(
      401,
      "assurance_required",
      {
        error: "insufficient_user_authentication",
        ...(scopes.length > 0 && { scope: scopes }),
        ...(acr.length > 0 && { acrValues: acr }),
        ...(login.maxAgeSeconds !== undefined && { maxAgeSeconds: login.maxAgeSeconds }),
      },
      scheme,
      access.proof === "dpop",
    );
  }

  /**
   * The rules of the server. A server that answers no list without a session
   * is asked again inside the session of the caller.
   */
  #load(as: ZitadelMcpAuthInfo | undefined, context?: Context): Promise<Rules> {
    if (this.#options.rulesPerRequest) {
      const rules = this.#list(as);
      return context === undefined ? rules : rules.catch(() => this.#list(as, context));
    }
    // The rules of the server are the same for every caller, so they are read once.
    this.#rules ??= this.#list(undefined).catch((error: unknown) => {
      this.#rules = undefined;
      throw error;
    });
    return context === undefined ? this.#rules : this.#rules.catch(() => this.#inSession(context));
  }

  #inSession(context: Context): Promise<Rules> {
    const known = this.#sessions.get(context.session);
    if (known !== undefined) {
      return known.rules;
    }
    // An owner at its limit gives up its own oldest session, before any other owner's is dropped.
    const owned = [...this.#sessions].filter(([, entry]) => entry.owner === context.owner);
    if (owned.length >= maxSessionRules) {
      this.#sessions.delete(owned[0]?.[0] as string);
    }
    if (this.#sessions.size >= maxSessionRules) {
      this.#sessions.delete(this.#sessions.keys().next().value as string);
    }
    const rules = this.#list(undefined, context).catch((error: unknown) => {
      this.#sessions.delete(context.session);
      throw error;
    });
    this.#sessions.set(context.session, { owner: context.owner, rules });
    return rules;
  }

  async #list(as: ZitadelMcpAuthInfo | undefined, context?: Context): Promise<Rules> {
    const all = async (method: string, field: string, key: string): Promise<Entry[]> => {
      const out: Entry[] = [];
      let cursor: unknown;
      for (let page = 0; page < maxPages; page++) {
        const result = await this.#call(
          method,
          cursor === undefined ? {} : { cursor },
          as,
          context,
        );
        for (const item of (result[field] as unknown[] | undefined) ?? []) {
          const name = String(record(item)[key]);
          const declared = record(item).arguments;
          out.push({
            match: key === "uriTemplate" ? await template(name) : (other) => other === name,
            meta: record(item)._meta,
            address: key === "uri" ? name : undefined,
            names: Array.isArray(declared)
              ? declared.map((one) => String(record(one).name))
              : properties(record(item).inputSchema),
          });
        }
        cursor = result.nextCursor ?? undefined;
        if (cursor === undefined) {
          return out;
        }
      }
      // A rule that was not read cannot protect its entry.
      throw new ZitadelAuthError("server_unavailable", {});
    };
    const [tools, prompts, resources, templates] = await Promise.all([
      all("tools/list", "tools", "name"),
      all("prompts/list", "prompts", "name"),
      all("resources/list", "resources", "uri"),
      all("resources/templates/list", "resourceTemplates", "uriTemplate"),
    ]);
    return { tools, prompts, resources: [...resources, ...templates] };
  }

  /**
   * One list call through the `fetch` of the SDK. A server that rejects the
   * 2025 protocol is asked again in the newer form.
   */
  async #call(
    method: string,
    params: Message,
    as: ZitadelMcpAuthInfo | undefined,
    context?: Context,
  ): Promise<Message> {
    const session: Record<string, string> = context
      ? {
          "mcp-session-id": context.session,
          ...(context.version !== null && { "mcp-protocol-version": context.version }),
        }
      : {};
    const answered =
      (await this.#post(method, params, session, as)) ??
      (await this.#post(
        method,
        {
          ...params,
          _meta: {
            "io.modelcontextprotocol/protocolVersion": modernProtocol,
            "io.modelcontextprotocol/clientInfo": { name: "zitadel-endpoint", version: "1" },
            "io.modelcontextprotocol/clientCapabilities": {},
          },
        },
        { "mcp-protocol-version": modernProtocol, "mcp-method": method },
        as,
      ));
    if (answered === undefined) {
      throw new ZitadelAuthError("server_unavailable", {});
    }
    return answered;
  }

  /**
   * The result of a call, answered as JSON or as events, or `undefined`.
   */
  async #post(
    method: string,
    params: Message,
    headers: Readonly<Record<string, string>>,
    as: ZitadelMcpAuthInfo | undefined,
  ): Promise<Message | undefined> {
    const request = new Request(this.#options.resourceUrl, {
      method: "POST",
      headers: {
        accept: "application/json, text/event-stream",
        "content-type": "application/json",
        host: this.#resource.host,
        ...headers,
        ...(as && { authorization: `Bearer ${as.token}` }),
      },
      // A transport routes answers by id, so it must not be that of a caller.
      body: JSON.stringify({ jsonrpc: "2.0", id: crypto.randomUUID(), method, params }),
    });
    const response = await this.#handler.fetch(request, as && { authInfo: as });
    const text = await response.text();
    const data = response.headers.get("content-type")?.startsWith("text/event-stream")
      ? text
          .split("\n")
          .filter((line) => line.startsWith("data:"))
          .map((line) => line.slice(5))
      : [text];
    for (const one of data) {
      const answer = record(JSON.parse(one.trim() || "null"));
      if (answer.result !== undefined) {
        return record(answer.result);
      }
      // A server without this kind of entry does not know the method.
      if (record(answer.error).code === -32601) {
        return {};
      }
    }
    return undefined;
  }
}

/**
 * Carries a refusal through the span of a tool call.
 */
class Refused extends ZitadelAuthError {
  readonly response: Response;

  constructor(code: ZitadelErrorCode, response: Response) {
    super(code, {});
    this.response = response;
  }
}

/**
 * The matcher of a resource template, the one of the SDK, so that the endpoint and
 * the server never read a URI in two ways.
 */
async function template(uri: string): Promise<(name: string) => boolean> {
  const { UriTemplate } = await import("@modelcontextprotocol/server");
  const compiled = new UriTemplate(uri);
  return (name) => {
    try {
      return name === uri || compiled.match(name) !== null;
    } catch {
      // The SDK refuses a URI that is too long.
      return false;
    }
  };
}

/**
 * The answer to a preflight, with the parameter headers that it asks for.
 */
function preflight(request: Request): Record<string, string> {
  const asked = (request.headers.get("access-control-request-headers") ?? "")
    .split(",")
    .map((name) => name.trim())
    .filter((name) => parameterHeader.test(name));
  return {
    ...preflightHeaders,
    "access-control-allow-headers": [
      preflightHeaders["access-control-allow-headers"],
      ...asked,
    ].join(", "),
  };
}

/**
 * Who a session belongs to: the caller, with the team, roles and scopes it holds. A
 * token with other rights than the ones that opened the session finds no session.
 */
function ownerOf(principal: ZitadelPrincipal | undefined): string {
  if (principal === undefined) {
    return "anonymous";
  }
  const { iss, client_id: clientId, azp } = principal.claims;
  return JSON.stringify([
    principal.kind,
    iss ?? null,
    clientId ?? azp ?? null,
    principal.id,
    principal.team ?? null,
    principal.roles().map(String),
    principal.scopes.map(String),
  ]);
}

/**
 * The message, and one subscription for every resource that it listens to.
 * `undefined` for a malformed list, or for more resources than one call can
 * have checked.
 */
function subscribed(message: Message): readonly Message[] | undefined {
  if (message.method !== "subscriptions/listen") {
    return [message];
  }
  const notifications = record(message.params).notifications;
  if (notifications !== undefined && record(notifications) !== notifications) {
    return undefined;
  }
  const uris = record(notifications).resourceSubscriptions ?? [];
  if (!Array.isArray(uris) || uris.some((uri) => typeof uri !== "string")) {
    return undefined;
  }
  if (uris.length > maxSubscriptions) {
    return undefined;
  }
  return [
    message,
    ...uris.map((uri) => ({ id: message.id, method: "resources/subscribe", params: { uri } })),
  ];
}

/**
 * The list and the name of the entry that a method names.
 */
function entryOf(
  method: string,
  params: Message,
): { list: keyof Rules; name: unknown } | undefined {
  switch (method) {
    case "tools/call":
      return { list: "tools", name: params.name };
    case "prompts/get":
      return { list: "prompts", name: params.name };
    case "resources/read":
    case "resources/subscribe":
    case "resources/unsubscribe":
      return { list: "resources", name: params.uri };
    case "completion/complete": {
      const ref = record(params.ref);
      return ref.type === "ref/prompt"
        ? { list: "prompts", name: ref.name }
        : { list: "resources", name: ref.uri };
    }
    default:
      return undefined;
  }
}

function authInfo(
  principal: ZitadelPrincipal,
  token: string,
  calls?: ReadonlyMap<unknown, ZitadelToolCall>,
): ZitadelMcpAuthInfo {
  const expiry = principal.claims.exp;
  const { team, acr, amr, authTime } = principal;
  return {
    token,
    clientId: principal.clientId ?? "",
    scopes: principal.scopes.map(String),
    ...(typeof expiry === "number" && { expiresAt: expiry }),
    extra: {
      principal,
      team,
      roles: principal
        .roles(team)
        .filter((role) => principal.holds(role))
        .map(String),
      acr,
      amr,
      authTime,
      ...(calls && { calls }),
    },
  };
}

/**
 * The endpoint of an MCP server, the function form of `new ZitadelMcpEndpoint`.
 *
 * @throws ZitadelAuthError `config_invalid`
 * @example
 * ```ts
 * export default mcp(auth, createMcpHandler(createServer), {
 *   resourceUrl: ZitadelResourceUrl.from("https://mcp.example.com/mcp"),
 * });
 * ```
 */
export function mcp(
  auth: ZitadelAuth,
  handler: ZitadelMcpHandler,
  options: ZitadelMcpEndpointOptions,
): ZitadelMcpEndpoint {
  return new ZitadelMcpEndpoint(auth, handler, options);
}
