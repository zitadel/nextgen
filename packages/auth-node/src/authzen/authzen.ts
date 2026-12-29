import { authorizedFetch } from "../token/client.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import { isSecureUrl } from "../metadata/metadata.ts";
import type {
  ZitadelAnswer,
  ZitadelDecider,
  ZitadelQuestion,
  ZitadelSubject,
} from "../permission/permission.ts";
import type { ZitadelAuth } from "../auth.ts";
import type { ZitadelCallOptions } from "../port/port.ts";
import type { ZitadelTokenSource } from "../token/token.ts";
import { ZitadelCelSubset, type ZitadelExpressionEvaluator } from "./expression.ts";

export { ZitadelCelSubset, type ZitadelExpressionEvaluator };

/**
 * The type and ID of a subject or resource.
 */
export interface ZitadelEntity {
  readonly type: string;
  readonly id: string;
}

/**
 * One filled AuthZEN question.
 */
export interface ZitadelEvaluation {
  readonly subject: ZitadelEntity;
  readonly action: string;
  readonly resource: ZitadelEntity;
  readonly context: Readonly<Record<string, unknown>>;
}

/**
 * Answers filled COAZ questions for the MCP gate.
 */
export interface ZitadelCoazEvaluator {
  evaluate(
    questions: readonly ZitadelEvaluation[],
    options?: ZitadelCallOptions,
  ): Promise<readonly ZitadelAnswer[]>;
}

/**
 * How types and IDs are written. ZITADEL takes them as they are.
 */
export type ZitadelIdEncoding = "none" | "openfga";

export interface ZitadelAuthZenConfig {
  /**
   * The base address of the PDP. Default: read from the discovery of the issuer.
   */
  readonly endpoint?: string | undefined;
  /**
   * The token that is sent to the PDP.
   */
  readonly tokenSource?: ZitadelTokenSource | undefined;
  /**
   * The most questions in one call. Default 20.
   */
  readonly maxEvaluations?: number | undefined;
  /**
   * `openfga` percent-encodes `:`, `#`, `@` and white space. Default `none`.
   */
  readonly idEncoding?: ZitadelIdEncoding | undefined;
  readonly timeoutMs?: number | undefined;
}

/**
 * What the decider takes from `ZitadelAuth`.
 */
export interface ZitadelAuthZenSource {
  readonly issuer: string;
  readonly fetch: typeof fetch;
  /**
   * The time limit of a call.
   */
  readonly timeoutMs: number;
  readonly serviceTokenSource?: (() => ZitadelTokenSource) | undefined;
}

interface Endpoints {
  readonly one: string;
  readonly all: string | undefined;
}

// An address with a user name could send the token to another place.
function isEndpoint(value: unknown): value is string {
  if (typeof value !== "string" || !isSecureUrl(value)) {
    return false;
  }
  const { username, password } = new URL(value);
  return username === "" && password === "";
}

const answerLimit = 1 << 20;

// A part of a longer answer is no answer.
async function limitedJson(response: Response): Promise<unknown> {
  const decoder = new TextDecoder();
  let text = "";
  let size = 0;
  for await (const chunk of (response.body ?? []) as AsyncIterable<Uint8Array>) {
    size += chunk.byteLength;
    if (size > answerLimit) {
      throw new ZitadelAuthError("server_unavailable", {});
    }
    text += decoder.decode(chunk, { stream: true });
  }
  return JSON.parse(text + decoder.decode());
}

// An answer without a decision is no answer.
function answerOf(value: unknown): ZitadelAnswer {
  const decision = (value as { readonly decision?: unknown } | null | undefined)?.decision;
  if (typeof decision !== "boolean") {
    throw new ZitadelAuthError("server_unavailable", {});
  }
  return { allowed: decision };
}

// The well-known part goes between the host and the path of the identifier of
// the decision point (AuthZEN 1.0, section 9.2).
function configurationUrl(identifier: string): string {
  const url = new URL(identifier);
  url.pathname = `/.well-known/authzen-configuration${url.pathname.replace(/\/$/, "")}`;
  return url.href;
}

/**
 * An AuthZEN 1.0 client. It answers actions, and COAZ questions of the MCP gate.
 *
 * @example
 * ```ts
 * const decider = new ZitadelAuthZenDecider(auth, { maxEvaluations: 20 });
 * ```
 */
export class ZitadelAuthZenDecider implements ZitadelDecider, ZitadelCoazEvaluator {
  readonly answers: readonly ZitadelSubject["kind"][] = ["action"];
  readonly #source: ZitadelAuthZenSource;
  readonly #options: ZitadelAuthZenConfig;
  #endpoints: Endpoints | undefined;

  readonly #clients = new Map<string, typeof fetch>();

  constructor(auth: ZitadelAuth | ZitadelAuthZenSource, options: ZitadelAuthZenConfig = {}) {
    if (options.endpoint !== undefined && !isEndpoint(options.endpoint)) {
      throw new ZitadelAuthError("config_invalid", { field: "endpoint" });
    }
    if (options.maxEvaluations !== undefined && !(options.maxEvaluations >= 1)) {
      throw new ZitadelAuthError("config_invalid", { field: "maxEvaluations" });
    }
    // What the decider needs of `ZitadelAuth` is not public there.
    this.#source =
      "services" in auth
        ? {
            issuer: auth.issuer,
            fetch: auth.services.fetch,
            timeoutMs: auth.services.timeoutMs,
            serviceTokenSource: () => auth.serviceTokenSource(),
          }
        : auth;
    this.#options = options;
  }

  async decide(
    questions: readonly ZitadelQuestion[],
    options?: ZitadelCallOptions,
  ): Promise<readonly ZitadelAnswer[]> {
    return this.evaluateAll(
      questions.map(({ principal, subject, object, team }) => {
        if (subject.kind !== "action" || object === undefined) {
          throw new ZitadelAuthError("config_invalid", { field: "decider" });
        }
        return {
          subject: { type: "identity", id: principal.id },
          action: subject.value,
          resource: { type: object.type, id: object.id },
          context: team === undefined ? {} : { team },
        };
      }),
      options,
    );
  }

  /**
   * The questions of one MCP call. The server can stop at the first no.
   */
  evaluate(
    questions: readonly ZitadelEvaluation[],
    options?: ZitadelCallOptions,
  ): Promise<readonly ZitadelAnswer[]> {
    return this.#ask("deny_on_first_deny", questions, options);
  }

  /**
   * Answers every question, also the ones after a no. A list of entries needs
   * that.
   */
  evaluateAll(
    questions: readonly ZitadelEvaluation[],
    options?: ZitadelCallOptions,
  ): Promise<readonly ZitadelAnswer[]> {
    return this.#ask("execute_all", questions, options);
  }

  async #ask(
    semantic: "execute_all" | "deny_on_first_deny",
    questions: readonly ZitadelEvaluation[],
    options?: ZitadelCallOptions,
  ): Promise<readonly ZitadelAnswer[]> {
    if (questions.length === 0) {
      return [];
    }
    if (questions.length > (this.#options.maxEvaluations ?? 20)) {
      throw new ZitadelAuthError("config_invalid", { field: "maxEvaluations" });
    }
    const entity = ({ type, id }: ZitadelEntity): ZitadelEntity => ({
      type: this.#encode(type),
      id: this.#encode(id),
    });
    const evaluations = questions.map((one) => ({
      subject: entity(one.subject),
      action: { name: one.action },
      resource: entity(one.resource),
      context: one.context,
    }));
    const { one: single, all } = await this.#find(options);
    if (evaluations.length > 1 && all !== undefined) {
      const body = await this.#call(
        all,
        { evaluations, options: { evaluations_semantic: semantic } },
        options,
        true,
      );
      if (body !== undefined) {
        const found = Array.isArray(body.evaluations) ? body.evaluations.map(answerOf) : [];
        const stopped = semantic === "deny_on_first_deny" && found.at(-1)?.allowed === false;
        if (found.length > questions.length || (found.length < questions.length && !stopped)) {
          throw new ZitadelAuthError("server_unavailable", {});
        }
        return questions.map((_, at) => found[at] ?? { allowed: false });
      }
    }
    // A server without the plural address answers one question at a time.
    const found: ZitadelAnswer[] = [];
    for (const one of evaluations) {
      found.push(answerOf(await this.#call(single, one, options)));
    }
    return found;
  }

  #encode(value: string): string {
    return this.#options.idEncoding === "openfga"
      ? value.replace(/[:#@%\s]/g, (char) => encodeURIComponent(char))
      : value;
  }

  // The endpoints are read from the metadata of the decision point once.
  async #find(options?: ZitadelCallOptions): Promise<Endpoints> {
    const given = this.#options.endpoint?.replace(/\/$/, "");
    if (given !== undefined) {
      return { one: `${given}/access/v1/evaluation`, all: `${given}/access/v1/evaluations` };
    }
    if (this.#endpoints !== undefined) {
      return this.#endpoints;
    }
    const { issuer } = this.#source;
    const document = await this.#call(configurationUrl(issuer), undefined, options);
    const {
      policy_decision_point: point,
      access_evaluation_endpoint: one,
      access_evaluations_endpoint: all,
    } = document;
    // AuthZEN 1.0: the document must name the identifier that it was read for.
    if (typeof point !== "string" || point.replace(/\/$/, "") !== issuer.replace(/\/$/, "")) {
      throw new ZitadelAuthError("config_invalid", { field: "policy_decision_point" });
    }
    if (!isEndpoint(one) || !(all === undefined || isEndpoint(all))) {
      throw new ZitadelAuthError("config_invalid", { field: "authzen configuration" });
    }
    this.#endpoints = { one, all };
    return this.#endpoints;
  }

  // One client per origin of the decision point, which keeps its nonce.
  #bound(source: ZitadelTokenSource, url: string): typeof fetch {
    const { origin } = new URL(url);
    let found = this.#clients.get(origin);
    if (found === undefined) {
      found = authorizedFetch(source, {
        origins: [origin],
        fetch: this.#source.fetch,
      });
      this.#clients.set(origin, found);
    }
    return found;
  }

  async #call(
    url: string,
    body: unknown,
    options?: ZitadelCallOptions,
    optional?: false,
  ): Promise<Record<string, unknown>>;
  async #call(
    url: string,
    body: unknown,
    options: ZitadelCallOptions | undefined,
    optional: boolean | undefined,
  ): Promise<Record<string, unknown> | undefined>;
  async #call(
    url: string,
    body: unknown,
    options?: ZitadelCallOptions,
    optional?: boolean,
  ): Promise<Record<string, unknown> | undefined> {
    const { fetch, timeoutMs, serviceTokenSource } = this.#source;
    const headers: Record<string, string> = { accept: "application/json" };
    const source = this.#options.tokenSource ?? serviceTokenSource?.();
    // A DPoP-bound token goes with its proof.
    const bound = body !== undefined && source?.proof !== undefined && "thumbprint" in source.proof;
    if (body !== undefined && source !== undefined && !bound) {
      headers.authorization = `Bearer ${(await source.token(options)).reveal()}`;
    }
    if (body !== undefined) {
      headers["content-type"] = "application/json";
    }
    const timeout = AbortSignal.timeout(this.#options.timeoutMs ?? timeoutMs);
    let response: Response;
    let value: unknown;
    try {
      const send = bound ? this.#bound(source, url) : fetch;
      response = await send(url, {
        method: body === undefined ? "GET" : "POST",
        headers,
        ...(body !== undefined && { body: JSON.stringify(body) }),
        redirect: "error",
        signal: options?.signal ? AbortSignal.any([options.signal, timeout]) : timeout,
      });
      value = response.status === 200 ? await limitedJson(response) : undefined;
    } catch (cause) {
      options?.signal?.throwIfAborted();
      if (ZitadelAuthError.is(cause)) {
        throw cause;
      }
      throw new ZitadelAuthError("server_unavailable", {}, { cause });
    }
    if (optional && response.status === 404) {
      return undefined;
    }
    if (typeof value !== "object" || value === null) {
      throw new ZitadelAuthError(
        response.status >= 500 ? "server_unavailable" : "server_refused",
        {},
      );
    }
    return value as Record<string, unknown>;
  }
}

/**
 * The resource of a COAZ question.
 */
export type ZitadelCoazResource = ZitadelEntity;

/**
 * One AuthZEN question with literals and `$` expressions.
 */
export interface ZitadelCoazEvaluation {
  readonly subject?: { readonly type: string; readonly id: string } | undefined;
  readonly action: { readonly name: string };
  readonly resource: ZitadelCoazResource;
  readonly context?: Readonly<Record<string, unknown>> | undefined;
}
