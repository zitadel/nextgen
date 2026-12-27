import {
  checkCoaz,
  coazQuestions,
  fillCoaz,
  type ZitadelCoazEvaluation,
  type ZitadelEvaluation,
  type ZitadelExpressionEvaluator,
} from "../authzen/authzen.ts";
import type { ZitadelPrincipal } from "../dialect/dialect.ts";

type Message = Readonly<Record<string, unknown>>;

export interface ZitadelCoazInput {
  readonly principal: ZitadelPrincipal;
  readonly message: Message;
  /**
   * The declared mappings of the entries that the message names.
   */
  readonly mappings: readonly unknown[];
  /**
   * The values of `aud` that name this server.
   */
  readonly audiences: readonly [string, ...string[]];
  readonly evaluator?: ZitadelExpressionEvaluator | undefined;
}

function record(value: unknown): Message {
  return typeof value === "object" && value !== null && !Array.isArray(value)
    ? (value as Message)
    : {};
}

/**
 * Whether the policy decision point is asked about a method.
 *
 * @example
 * ```ts
 * if (needsDecision(mapping)) { await evaluator.evaluate(mapping); }
 * ```
 */
export function needsDecision(method: unknown): boolean {
  return (
    typeof method === "string" &&
    !["initialize", "ping", "server/discover"].includes(method) &&
    !method.startsWith("notifications/")
  );
}

/**
 * The questions of one message: the declared mappings, else the default of the
 * COAZ-MCP binding. `undefined` for a method that the binding does not name.
 *
 * @throws ZitadelAuthError `config_invalid` if a mapping cannot be filled.
 * @example
 * ```ts
 * const questions = questionsOf({ principal, message, mappings: [], audiences: [url] });
 * ```
 */
export function questionsOf(input: ZitadelCoazInput): readonly ZitadelEvaluation[] | undefined {
  const { principal, message, mappings } = input;
  const params = record(message.params);
  if (mappings.length > 0) {
    const values = { token: principal.claims, params };
    return mappings
      .flatMap((mapping) => coazQuestions(mapping))
      .map((one) => fillCoaz(one, values, input.evaluator));
  }
  const audience = [principal.claims.aud].flat();
  const server =
    typeof principal.claims.aud === "string"
      ? principal.claims.aud
      : (input.audiences.find((one) => audience.includes(one)) ?? input.audiences[0]);
  const method = message.method as string;
  const agent = principal.clientId;
  // Values of the request are data, never expressions.
  const question = (
    action: string,
    type: string,
    id: unknown,
    context = {},
  ): ZitadelEvaluation => ({
    subject: { type: "identity", id: principal.id },
    action,
    resource: { type, id: String(id ?? "") },
    context: { ...(agent !== undefined && { agent: String(agent) }), ...context },
  });
  const ref = record(params.ref);
  switch (method) {
    case "tools/list":
    case "resources/list":
    case "resources/templates/list":
    case "prompts/list":
    case "tasks/list":
      return [question(method, "mcp_server", server)];
    case "logging/setLevel":
      return [question(method, "mcp_server", server, { level: params.level })];
    case "tools/call":
      return [question(method, "tool", params.name)];
    case "prompts/get":
      return [question(method, "prompt", params.name)];
    case "resources/read":
    case "resources/subscribe":
    case "resources/unsubscribe":
      return [question(method, "resource", params.uri)];
    case "completion/complete":
      return ref.type === "ref/prompt"
        ? [question(method, "prompt", ref.name)]
        : [question(method, "resource", ref.uri)];
    case "tasks/get":
    case "tasks/result":
    case "tasks/cancel":
      return [question(method, "task", params.taskId)];
    case "subscriptions/listen": {
      // Each resource is asked about as its own message.
      const { notifications } = params;
      return [
        question(method, "mcp_server", server, {
          ...(notifications !== undefined && { notifications }),
        }),
      ];
    }
    default:
      return undefined;
  }
}

/**
 * The JSON-RPC error of the binding, with the ID of the request.
 *
 * @example
 * ```ts
 * return coazError(id, "refused");
 * ```
 */
export function coazError(id: unknown, code: -32001 | -32602 | -32603): Response {
  return Response.json({
    jsonrpc: "2.0",
    id: id ?? null,
    error: { code, message: code === -32602 ? "config_invalid" : "permission_missing" },
  });
}

/**
 * The `_meta` of a tool whose every call the policy decision point allows or
 * refuses. The subject is always the caller.
 *
 * @throws ZitadelAuthError `config_invalid`
 * @example
 * ```ts
 * server.registerTool(
 *   "refund",
 *   { _meta: coaz({ action: { name: "refund" }, resource: { type: "invoice", id: "1" } }) },
 *   refund,
 * );
 * ```
 */
export function coaz(evaluation: ZitadelCoazEvaluation): {
  "net.openid.authzen/coaz-mcp": { evaluation: ZitadelCoazEvaluation };
} {
  const filled = { ...evaluation, subject: { type: "identity", id: "$token.sub" } };
  checkCoaz(filled);
  return { "net.openid.authzen/coaz-mcp": { evaluation: filled } };
}
