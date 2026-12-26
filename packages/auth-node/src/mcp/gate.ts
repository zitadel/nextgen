import { ZitadelAttributes } from "../telemetry/attributes.ts";
import { observe, server } from "../telemetry/channel.ts";
import type { ZitadelProofChecker } from "../proof/signature.ts";
import { type ZitadelAuth, warn } from "../auth.ts";
import {
  coazKey,
  coazQuestions,
  type ZitadelCoazEvaluator,
  type ZitadelExpressionEvaluator,
} from "../authzen/authzen.ts";
import { type ZitadelAssurance, meetsAssurance } from "../authorize/authorize.ts";
import { ZitadelAccessToken } from "../credential/credential.ts";
import type {
  ZitadelPrincipal,
  ZitadelPrincipalKind,
  ZitadelTokenVerifier,
} from "../dialect/dialect.ts";
import {
  ZitadelAuthError,
  ZitadelChallenge,
  type ZitadelChallengeFields,
  type ZitadelErrorCode,
} from "../failure/failure.ts";
import { refuse, type ZitadelRefuse } from "../guard/guard.ts";
import {
  type ZitadelAudience,
  type ZitadelResourceUrl,
  ZitadelRole,
  ZitadelScope,
} from "../identifier/identifiers.ts";
import type { ZitadelCallOptions } from "../port/port.ts";
import { ZitadelResourceDocument } from "../resource/resource.ts";
import { accessKey, parseAccess, type ZitadelAccess } from "./access.ts";
import {
  type ZitadelUrlQuestionState,
  type ZitadelToolCall,
  type ZitadelToolContext,
  type ZitadelUrlAnswer,
  type ZitadelUrlQuestion,
  ZitadelUrlQuestions,
} from "./question.ts";
import { aiCatalog, serverCard, type ZitadelServerCard } from "./card.ts";
import { coazError, needsDecision, questionsOf } from "./coaz.ts";

/**
 * What the gate passes to the SDK about the caller, the `AuthInfo` of the SDK.
 */
export interface ZitadelMcpAuthInfo {
  token: string;
  clientId: string;
  scopes: string[];
  expiresAt?: number;
  extra: Record<string, unknown>;
}

/**
 * The SDK endpoint that the gate protects, such as the result of `createMcpHandler`.
 */
export interface ZitadelMcpHandler {
  fetch(
    request: Request,
    options?: { authInfo?: ZitadelMcpAuthInfo; parsedBody?: unknown },
  ): Promise<Response>;
}

/**
 * The options of one {@link ZitadelMcpGate}.
 */
export interface ZitadelMcpGateOptions {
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
   * The `Host` values that the gate serves. Default: the host of `resourceUrl`.
   */
  readonly hosts?: readonly string[] | undefined;
  /**
   * Default true.
   */
  readonly anonymousListing?: boolean | undefined;
  /**
   * Read the rules on every request, for a server whose tools differ per caller.
   */
  readonly rulesPerRequest?: boolean | undefined;
  readonly mfaAcrValues?: readonly string[] | undefined;
  /**
   * Every checker must pass, for each call with a token.
   */
  readonly proofs?: readonly ZitadelProofChecker[] | undefined;
  /**
   * Turns on COAZ: every method with a token is asked about.
   */
  readonly coaz?: ZitadelCoazEvaluator | undefined;
  /**
   * Fills the expressions of COAZ mappings. Default: the CEL subset.
   */
  readonly expressionEvaluator?: ZitadelExpressionEvaluator | undefined;
}

interface Entry {
  readonly match: (name: string) => boolean;
  readonly meta: unknown;
}

interface Rules {
  readonly tools: Entry[];
  readonly prompts: Entry[];
  readonly resources: Entry[];
}

type Message = Readonly<Record<string, unknown>>;

const open = new Set([
  "initialize",
  "ping",
  "server/discover",
  "tools/list",
  "prompts/list",
  "resources/list",
  "resources/templates/list",
]);
const protocolKeys = ["method", "params", "name", "uri", "ref"];
const maxDepth = 64;

/**
 * Reads JSON strictly, so that the gate and the SDK never see two different
 * messages: no repeated key, no protocol key in another letter case, and at
 * most 64 levels.
 *
 * @example
 * ```ts
 * const body = parseStrict('{"a":1}');
 * ```
 */
export function parseStrict(text: string): unknown {
  const tokens = text.match(/"(?:\\.|[^"\\])*"|[{}[\]:,]/g) ?? [];
  const value: unknown = JSON.parse(text);
  const stack: { keys: Set<string> | undefined; key: string }[] = [];
  for (let index = 0; index < tokens.length; index++) {
    const token = tokens[index] as string;
    if (token === "{" || token === "[") {
      stack.push({ keys: token === "{" ? new Set() : undefined, key: "" });
      if (stack.length > maxDepth) {
        throw new SyntaxError("too deep");
      }
    } else if (token === "}" || token === "]") {
      stack.pop();
    } else if (token.startsWith('"') && tokens[index + 1] === ":") {
      const object = stack.at(-1);
      const key = JSON.parse(token) as string;
      if (object?.keys === undefined || object.keys.has(key)) {
        throw new SyntaxError("repeated key");
      }
      object.keys.add(key);
      object.key = key;
      // Arguments of a tool are case-sensitive, so only the protocol levels count.
      const protocol = stack
        .slice(0, -1)
        .every((level) => level.keys === undefined || level.key === "params");
      const lower = key.toLowerCase();
      if (protocol && lower !== key && protocolKeys.includes(lower)) {
        throw new SyntaxError("key in another case");
      }
    }
  }
  return value;
}

function record(value: unknown): Message {
  return typeof value === "object" && value !== null && !Array.isArray(value)
    ? (value as Message)
    : {};
}

function template(uri: string): (name: string) => boolean {
  const parts = uri.split(/(\{[^}]*\})/).map((part) => {
    if (!part.startsWith("{")) {
      return part.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
    }
    return /^\{[+#]/.test(part) ? ".*" : "[^/?#]*";
  });
  const pattern = new RegExp(`^${parts.join("")}$`);
  return (name) => name === uri || pattern.test(name);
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
 * Checks every MCP request before the SDK runs it, and serves the metadata of
 * the MCP server, RFC 9728.
 *
 * @example
 * ```ts
 * export default new ZitadelMcpGate(auth, createMcpHandler(createServer), {
 *   resourceUrl: ZitadelResourceUrl.from("https://mcp.example.com/mcp"),
 * });
 * ```
 */
export class ZitadelMcpGate {
  readonly #auth: ZitadelAuth;
  readonly #handler: ZitadelMcpHandler;
  readonly #options: ZitadelMcpGateOptions;
  readonly #resource: URL;
  readonly #metadataUrl: string;
  readonly #bodyLimit: number;
  readonly #hosts: ReadonlySet<string>;
  readonly #callers: readonly ZitadelPrincipalKind[];
  readonly #questions: ZitadelUrlQuestions;
  #rules: Promise<Rules> | undefined;

  /**
   * @throws ZitadelAuthError `config_invalid`
   */
  constructor(auth: ZitadelAuth, handler: ZitadelMcpHandler, options: ZitadelMcpGateOptions) {
    const invalid = (field: string) => new ZitadelAuthError("config_invalid", { field });
    const resource = URL.parse(options.resourceUrl);
    const local =
      resource !== null && ["localhost", "127.0.0.1", "[::1]"].includes(resource.hostname);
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
    if (options.audiences?.some((audience) => String(audience) !== String(options.resourceUrl))) {
      // Every token for a shared audience works at each server that accepts it.
      warn(invalid("audiences"));
    }
    this.#auth = auth;
    this.#handler = handler;
    this.#options = options;
    this.#resource = resource;
    this.#metadataUrl = metadataUrl;
    this.#bodyLimit = limit;
    this.#hosts = new Set((options.hosts ?? [resource.host]).map((host) => host.toLowerCase()));
    this.#callers = options.callers ?? ["user"];
    this.#questions = new ZitadelUrlQuestions(auth, options.resourceUrl);
  }

  /**
   * The handler of the card of this server, for the path of the endpoint plus
   * `/server-card`.
   *
   * @throws ZitadelAuthError `config_invalid`
   * @example
   * ```ts
   * const handle = gate.serverCard({ name: "com.example/todos", version: "1.0.0", description: "Todos." });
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
   * const handle = gate.aiCatalog();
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
   * const question = await gate.askUrl(ctx, { path: "/connect", message: "Connect first." });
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
   * await (await gate.urlAnswer(request)).complete();
   * ```
   */
  urlAnswer(request: Request, options?: ZitadelCallOptions): Promise<ZitadelUrlAnswer> {
    return this.#questions.answer(request, options);
  }

  /**
   * The metadata document, for a router that routes by path.
   */
  readonly metadata = async (): Promise<Response> => {
    const rules = await this.#load(undefined).catch(() => undefined);
    const scopes = new Set((this.#options.scopes ?? []).map(String));
    for (const entry of [rules?.tools, rules?.prompts, rules?.resources].flat()) {
      for (const scope of (record(record(entry?.meta)[accessKey]).scopes as
        | unknown[]
        | undefined) ?? []) {
        scopes.add(String(scope));
      }
    }
    return new ZitadelResourceDocument({
      resource: this.#options.resourceUrl,
      issuers: [this.#auth.issuer],
      scopes: [...scopes].map((scope) => ZitadelScope.from(scope)),
    }).toResponse();
  };

  // A token that is bound to a key is never accepted as a bearer token without its checker.
  async #checkProofs(request: Request, principal: ZitadelPrincipal): Promise<void> {
    const { proofs = [] } = this.#options;
    if (principal.claims.cnf !== undefined && proofs.length === 0) {
      throw new ZitadelAuthError("proof_invalid", {});
    }
    for (const checker of proofs) {
      await checker.check(request, principal.claims, { signal: request.signal });
    }
  }

  readonly fetch = async (request: Request): Promise<Response> => {
    const url = new URL(request.url);
    if (request.method === "GET" && url.pathname === new URL(this.#metadataUrl).pathname) {
      return this.metadata();
    }
    const host = request.headers.get("host") ?? url.host;
    if (!this.#hosts.has(host.toLowerCase())) {
      return new Response(null, { status: 421 });
    }
    const header = request.headers.get("authorization");
    const found = header === null ? null : /^Bearer +([A-Za-z0-9._~+/=-]+)$/i.exec(header);
    if (url.searchParams.has("access_token") || (header !== null && found === null)) {
      return this.#refuse(400, "token_invalid", { error: "invalid_request" });
    }
    let principal: ZitadelPrincipal | undefined;
    if (found?.[1] !== undefined) {
      try {
        principal = await this.#verify(found[1], request.signal);
        await this.#checkProofs(request, principal);
      } catch (error) {
        if (!ZitadelAuthError.is(error)) {
          throw error;
        }
        return error.temporary
          ? this.#response(
              refuse(503, error.code, { headers: { "retry-after": "1" }, problemDetails: true }),
            )
          : this.#refuse(401, error.code, { error: "invalid_token" });
      }
    }
    let body: Uint8Array<ArrayBuffer> | undefined;
    let parsed: unknown;
    const calls = new Map<unknown, ZitadelToolCall>();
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
      // MCP has no batches, and one rule check for many messages invites mistakes.
      if (Array.isArray(parsed)) {
        return new Response(null, { status: 400 });
      }
      const messages = [parsed];
      const caller = principal && authInfo(principal, found?.[1] as string);
      const decisions: { message: Message; mappings: unknown[] }[] = [];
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
          const mappings: unknown[] = [];
          const refused = await this.#check(message, principal, caller, mappings);
          if (refused !== undefined) {
            return refused;
          }
          decisions.push({ message, mappings });
        }
      }
      // The policy decision point is asked last, when every rule has passed.
      for (const { message, mappings } of decisions) {
        const refused = principal && (await this.#decide(principal, message, mappings, request));
        if (refused !== undefined) {
          return refused;
        }
      }
    } else if (principal === undefined) {
      return this.#refuse(401, "login_required");
    } else {
      const refused = this.#checkCaller(principal);
      if (refused !== undefined) {
        return refused;
      }
    }
    const forwarded = new Request(request.url, {
      method: request.method,
      headers: request.headers,
      signal: request.signal,
      ...(body !== undefined && { body }),
    });
    const run = () =>
      this.#handler.fetch(forwarded, {
        ...(principal !== undefined && {
          authInfo: authInfo(principal, found?.[1] as string, calls),
        }),
        ...(parsed !== undefined && { parsedBody: parsed }),
      });
    const [call] = calls.values();
    const answer = await (call === undefined
      ? run()
      : observe(
          ZitadelAttributes.spanMcpCall,
          {
            [ZitadelAttributes.mcpMethod]: "tools/call",
            [ZitadelAttributes.mcpTool]: call.name,
            ...server(this.#auth.issuer),
          },
          run,
        ));
    return this.#watch(answer);
  };

  /**
   * Forgets the rules when the server says that its lists changed.
   */
  #watch(response: Response): Response {
    if (
      response.body === null ||
      !response.headers.get("content-type")?.startsWith("text/event-stream")
    ) {
      return response;
    }
    const decoder = new TextDecoder();
    let tail = "";
    const body = response.body.pipeThrough(
      new TransformStream<Uint8Array, Uint8Array>({
        transform: (chunk, controller) => {
          const text = tail + decoder.decode(chunk, { stream: true });
          if (/"notifications\/(tools|prompts|resources)\/list_changed"/.test(text)) {
            this.#rules = undefined;
          }
          // A name can be cut between two chunks.
          tail = text.slice(-48);
          controller.enqueue(chunk);
        },
      }),
    );
    return new Response(body, response);
  }

  #verify(token: string, signal: AbortSignal): Promise<ZitadelPrincipal> {
    const audiences = this.#options.audiences ?? [
      this.#options.resourceUrl as string as ZitadelAudience,
    ];
    return (this.#options.verifier ?? this.#auth.tokenVerifier).verify(
      ZitadelAccessToken.from(token),
      { issuer: this.#auth.config.issuer, audiences: audiences as [ZitadelAudience] },
      { signal },
    );
  }

  #response(refused: ZitadelRefuse): Response {
    return (
      refused.problem?.toResponse(refused.headers) ??
      new Response(null, { status: refused.status, headers: refused.headers })
    );
  }

  #refuse(
    status: 400 | 401 | 403 | 500,
    code: ZitadelErrorCode,
    values?: ZitadelChallengeFields,
  ): Response {
    // A 403 without a reason has no challenge, or a client logs in again in a loop.
    const challenge =
      status === 401 || values !== undefined
        ? new ZitadelChallenge({ ...values, resourceMetadata: this.#metadataUrl })
        : undefined;
    return this.#response(refuse(status, code, { challenge, problemDetails: true }));
  }

  /**
   * The checks of every call with a token, before any rule.
   */
  #checkCaller(principal: ZitadelPrincipal): Response | undefined {
    if (!this.#callers.includes(principal.kind)) {
      return this.#refuse(403, "permission_missing");
    }
    const scopes = this.#options.scopes ?? [];
    if (!scopes.every((scope) => principal.hasScope(scope))) {
      return this.#refuse(403, "permission_missing", {
        error: "insufficient_scope",
        scope: scopes.map(String),
      });
    }
    return undefined;
  }

  async #check(
    message: Message,
    principal: ZitadelPrincipal | undefined,
    listAs: ZitadelMcpAuthInfo | undefined,
    mappings: unknown[],
  ): Promise<Response | undefined> {
    const method = message.method;
    const params = record(message.params);
    const named = typeof method === "string" ? entryOf(method, params) : undefined;
    if (named === undefined) {
      // A method that the gate does not know, and that names an entry, cannot be resolved.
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
        return this.#checkCaller(principal);
      }
      return anonymous ? undefined : this.#refuse(401, "login_required");
    }
    let rules: Rules;
    let entries: ZitadelAccess[];
    try {
      rules = await this.#load(principal === undefined ? undefined : listAs);
      // The SDK can look a URI up in its normal form, so both forms count.
      const forms = typeof named.name === "string" ? [named.name] : [];
      const normal =
        named.list === "resources" && forms[0] !== undefined
          ? URL.parse(forms[0])?.href
          : undefined;
      if (normal !== undefined) {
        forms.push(normal);
      }
      const matches = rules[named.list].filter((entry) => forms.some((form) => entry.match(form)));
      if (matches.length === 0) {
        return principal === undefined
          ? this.#refuse(401, "login_required")
          : this.#refuse(403, "permission_missing");
      }
      entries = matches.map((entry) => {
        const mapping = record(entry.meta)[coazKey];
        if (this.#options.coaz !== undefined && mapping !== undefined) {
          coazQuestions(mapping);
          mappings.push(mapping);
        }
        const value = record(entry.meta)[accessKey];
        return value === undefined ? {} : parseAccess(value);
      });
    } catch (error) {
      warn(error);
      return ZitadelAuthError.is(error, "config_invalid")
        ? this.#refuse(500, "config_invalid")
        : this.#response(
            refuse(503, "server_unavailable", {
              headers: { "retry-after": "1" },
              problemDetails: true,
            }),
          );
    }
    for (const access of entries) {
      const refused = this.#apply(access, principal, record(params.arguments), named.list);
      if (refused !== undefined) {
        return refused;
      }
    }
    return undefined;
  }

  /**
   * The policy enforcement point. Every doubt refuses the call.
   */
  async #decide(
    principal: ZitadelPrincipal,
    message: Message,
    mappings: readonly unknown[],
    request: Request,
  ): Promise<Response | undefined> {
    const { coaz, expressionEvaluator } = this.#options;
    if (coaz === undefined || !needsDecision(message.method)) {
      return undefined;
    }
    const { id } = message;
    try {
      const questions = questionsOf({
        principal,
        message,
        mappings,
        audiences: [
          String(this.#options.resourceUrl),
          ...(this.#options.audiences ?? []).map(String),
        ],
        evaluator: expressionEvaluator,
      });
      if (questions === undefined) {
        return coazError(id, -32001);
      }
      if (questions.some((one) => one.resource.id === "")) {
        return coazError(id, -32602);
      }
      const answers = await coaz.evaluate(questions, { signal: request.signal });
      if (answers.length !== questions.length) {
        return coazError(id, -32603);
      }
      return answers.every((one) => one.allowed) ? undefined : coazError(id, -32001);
    } catch (error) {
      warn(error);
      return coazError(id, ZitadelAuthError.is(error, "config_invalid") ? -32602 : -32603);
    }
  }

  /**
   * The rule of one entry, in the order that is the same in all libraries.
   */
  #apply(
    access: ZitadelAccess,
    principal: ZitadelPrincipal | undefined,
    args: Message,
    list: keyof Rules,
  ): Response | undefined {
    if (access.public === true) {
      return principal === undefined ? undefined : this.#checkCaller(principal);
    }
    const scopes = [
      ...new Set([...(this.#options.scopes ?? []).map(String), ...(access.scopes ?? [])]),
    ];
    const scope = scopes.join(" ");
    if (principal === undefined) {
      return this.#refuse(
        401,
        "login_required",
        scope === "" ? undefined : { scope: scope.split(" ") },
      );
    }
    if (
      !this.#callers.includes(principal.kind) ||
      !(access.callers ?? this.#callers).includes(principal.kind)
    ) {
      return this.#refuse(403, "permission_missing");
    }
    const roles = access.roles ?? [];
    if (roles.length > 0 && !roles.some((role) => principal.holds(ZitadelRole.from(role)))) {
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
    if (!scopes.every((one) => principal.hasScope(ZitadelScope.from(one)))) {
      return this.#refuse(403, "permission_missing", {
        error: "insufficient_scope",
        scope: scope.split(" "),
      });
    }
    return this.#checkLogin(access, principal);
  }

  #checkLogin(access: ZitadelAccess, principal: ZitadelPrincipal): Response | undefined {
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
    return this.#refuse(401, "assurance_required", {
      error: "insufficient_user_authentication",
      ...(acr.length > 0 && { acrValues: acr }),
      ...(login.maxAgeSeconds !== undefined && { maxAgeSeconds: login.maxAgeSeconds }),
    });
  }

  #load(as: ZitadelMcpAuthInfo | undefined): Promise<Rules> {
    if (this.#options.rulesPerRequest) {
      return this.#list(as);
    }
    // The rules of the server are the same for every caller, so they are read once.
    this.#rules ??= this.#list(undefined).catch((error: unknown) => {
      this.#rules = undefined;
      throw error;
    });
    return this.#rules;
  }

  async #list(as: ZitadelMcpAuthInfo | undefined): Promise<Rules> {
    const all = async (method: string, field: string, key: string): Promise<Entry[]> => {
      const out: Entry[] = [];
      let cursor: unknown;
      for (let page = 0; page < 100; page++) {
        const result = await this.#call(method, cursor === undefined ? {} : { cursor }, as);
        for (const item of (result[field] as unknown[] | undefined) ?? []) {
          const name = String(record(item)[key]);
          out.push({
            match: key === "uriTemplate" ? template(name) : (other) => other === name,
            meta: record(item)._meta,
          });
        }
        cursor = result.nextCursor;
        if (cursor === undefined) {
          break;
        }
      }
      return out;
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
   * One list call through the `fetch` of the SDK, answered as JSON or as events.
   */
  async #call(
    method: string,
    params: Message,
    as: ZitadelMcpAuthInfo | undefined,
  ): Promise<Message> {
    const request = new Request(this.#options.resourceUrl, {
      method: "POST",
      headers: {
        accept: "application/json, text/event-stream",
        "content-type": "application/json",
        host: this.#resource.host,
        ...(as && { authorization: `Bearer ${as.token}` }),
      },
      body: JSON.stringify({ jsonrpc: "2.0", id: 1, method, params }),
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
    throw new ZitadelAuthError("server_unavailable", {});
  }
}

/**
 * The message, and one subscription for every resource that it listens to.
 * `undefined` for a malformed list.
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
      roles: principal.roles(team).map(String),
      acr,
      amr,
      authTime,
      ...(calls && { calls }),
    },
  };
}
