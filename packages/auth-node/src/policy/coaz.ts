import {
  ZitadelCelSubset,
  type ZitadelCoazEvaluation,
  type ZitadelEvaluation,
  type ZitadelExpressionEvaluator,
} from "../authzen/authzen.ts";
import type { ZitadelPrincipal } from "../dialect/dialect.ts";
import { ZitadelAuthError } from "../failure/failure.ts";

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
 * The COAZ mapping of one tool: one question, or several that share members.
 */
export type ZitadelCoazMapping =
  | { readonly evaluation: ZitadelCoazEvaluation }
  | (Partial<ZitadelCoazEvaluation> & {
      readonly evaluations: readonly Partial<Omit<ZitadelCoazEvaluation, "subject">>[];
    });

/**
 * The `_meta` key of the COAZ mapping.
 */
export const coazKey = "net.openid.authzen/coaz-mcp";

const invalidMapping = () => new ZitadelAuthError("config_invalid", { field: "coaz" });
const members = new Set(["subject", "action", "resource", "context"]);

/**
 * The questions of a mapping, each one checked.
 *
 * @throws ZitadelAuthError `config_invalid`
 * @example
 * ```ts
 * const questions = coazQuestions(tool._meta?.["net.openid.authzen/coaz-mcp"]);
 * ```
 */
export function coazQuestions(mapping: unknown): readonly ZitadelCoazEvaluation[] {
  const top = objectOf(mapping);
  const { evaluation, evaluations, ...shared } = top;
  let list: readonly unknown[];
  if (evaluation !== undefined && Object.keys(top).length === 1) {
    list = [evaluation];
  } else if (
    evaluation === undefined &&
    Array.isArray(evaluations) &&
    evaluations.length > 0 &&
    // The subject is the caller of all questions, never of one.
    evaluations.every((one) => objectOf(one).subject === undefined)
  ) {
    list = evaluations.map((one) => ({ ...shared, ...objectOf(one) }));
  } else {
    throw invalidMapping();
  }
  return list.map((one) => {
    checkCoaz(one as ZitadelCoazEvaluation);
    return one as ZitadelCoazEvaluation;
  });
}

const expressionText = /^(\$\$.*|\$(token|params)((\.\??[A-Za-z_][A-Za-z0-9_]*)+)|[^$].*|)$/s;

function checkValues(value: unknown): void {
  if (typeof value === "string") {
    if (!expressionText.test(value)) {
      throw invalidMapping();
    }
  } else if (typeof value === "object" && value !== null) {
    Object.values(value).forEach(checkValues);
  }
}

/**
 * Checks a mapping when the rules are read, never later at a call.
 *
 * @throws ZitadelAuthError `config_invalid`
 * @example
 * ```ts
 * checkCoaz({ action: { name: "read" }, resource: { type: "doc", id: "$params.arguments.id" } });
 * ```
 */
export function checkCoaz(evaluation: ZitadelCoazEvaluation): void {
  const texts = [evaluation?.action?.name, evaluation?.resource?.type, evaluation?.resource?.id];
  if (
    texts.some((value) => typeof value !== "string") ||
    Object.keys(evaluation).some((key) => !members.has(key)) ||
    (evaluation.subject !== undefined && evaluation.subject.id !== "$token.sub")
  ) {
    throw invalidMapping();
  }
  checkValues(evaluation);
}

/**
 * Fills one mapping for one call. The subject is always the caller.
 *
 * @throws ZitadelAuthError `config_invalid` if a value is missing, or if a number
 * of the question is not a whole number up to 2^53-1.
 * @example
 * ```ts
 * const question = fillCoaz(evaluation, { token: principal.claims, params: message.params });
 * ```
 */
export function fillCoaz(
  evaluation: ZitadelCoazEvaluation,
  input: { readonly token: Readonly<Record<string, unknown>>; readonly params: unknown },
  evaluator: ZitadelExpressionEvaluator = ZitadelCelSubset,
): ZitadelEvaluation {
  checkCoaz(evaluation);
  const text = (expression: string): string => {
    const { present, value } = evaluator.evaluate(expression, input);
    // Another reader of the message could take any other number for another ID.
    const exact = typeof value === "string" ? value !== "" : Number.isSafeInteger(value);
    if (!present || !exact) {
      throw invalidMapping();
    }
    return String(value);
  };
  // A missing optional value leaves its member out.
  const fill = (value: unknown): { readonly present: boolean; readonly value: unknown } => {
    if (typeof value === "string") {
      return value.startsWith("$") ? evaluator.evaluate(value, input) : { present: true, value };
    }
    if (typeof value !== "object" || value === null) {
      return { present: true, value };
    }
    const filled = Object.entries(value)
      .map(([name, item]) => [name, fill(item)] as const)
      .filter(([, item]) => item.present)
      .map(([name, item]) => [name, item.value] as const);
    return {
      present: true,
      value: Array.isArray(value) ? filled.map(([, item]) => item) : Object.fromEntries(filled),
    };
  };
  return {
    subject: { type: evaluation.subject?.type ?? "identity", id: text("$token.sub") },
    action: text(evaluation.action.name),
    resource: { type: text(evaluation.resource.type), id: text(evaluation.resource.id) },
    context: fill(evaluation.context ?? {}).value as Record<string, unknown>,
  };
}

function objectOf(value: unknown): Readonly<Record<string, unknown>> {
  return typeof value === "object" && value !== null && !Array.isArray(value)
    ? (value as Readonly<Record<string, unknown>>)
    : {};
}
