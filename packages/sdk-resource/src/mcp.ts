/**
 * Wires {@link ZitadelResource} into the TypeScript MCP SDK (`@modelcontextprotocol/server`), so
 * an MCP server signs its users in through Zitadel: it serves the protected-resource metadata,
 * answers a call without a good token with the `401` an MCP client follows to sign in, and turns
 * a decision that waits for a person into a tool result the agent can act on.
 *
 * @packageDocumentation
 */

import {
  type CallToolResult,
  type CreateMcpHandlerOptions,
  createMcpHandler,
  fromJsonSchema,
  type McpServer,
  type ServerContext,
} from "@modelcontextprotocol/server";

import {
  approvalStatusTool,
  approvalViewHtml,
  approvalViewUri,
  viewMimeType,
} from "./approval-view";
import { ZitadelApprovalPending, ZitadelDenied, ZitadelUnauthorized } from "./errors";
import type { ZitadelCaller, ZitadelResource } from "./resource";

/**
 * Builds the MCP server for one verified call. It runs once per request, with the caller the
 * token names, so tools can close over who called.
 *
 * @example
 * ```ts
 * const factory: ZitadelMcpServerFactory = (caller) => {
 *   const server = new McpServer({ name: "shop", version: "1.0.0" });
 *   return server;
 * };
 * ```
 */
export type ZitadelMcpServerFactory = (caller: ZitadelCaller) => McpServer | Promise<McpServer>;

/**
 * The options of {@link ZitadelMcp.tool}.
 *
 * @example
 * ```ts
 * const options: ZitadelToolOptions = { scope: "refunds.write" };
 * ```
 */
export interface ZitadelToolOptions {
  /**
   * The scope the tool needs. A caller whose token lacks it gets an error result that names the
   * scope, and the tool does not run. When unset, any caller may run it.
   */
  readonly scope?: string;
}

/**
 * The MCP glue that {@link zitadelMcp} returns.
 *
 * @example
 * ```ts
 * const mcp: ZitadelMcp = zitadelMcp(zitadel);
 * ```
 */
export interface ZitadelMcp {
  /**
   * Makes the HTTP handler of the MCP server: a function from `Request` to `Response` for the
   * route at the API's identifier.
   *
   * A request without a token that verifies gets the `401` of
   * {@link ZitadelResource.unauthorized}, without reaching the server. A verified one is served
   * by the server `factory` builds for its caller, through the MCP SDK's `createMcpHandler`, with
   * the token's details as the request's `authInfo`. A `GET` of
   * {@link ZitadelResource.metadataUrl}'s path gets the metadata, for a server that routes every
   * path to one handler.
   *
   * @param factory - Builds the MCP server for a caller.
   * @param options - Passed on to `createMcpHandler`.
   * @returns The handler.
   *
   * @example
   * ```ts
   * export const POST = mcp.handler((caller) => buildServer(caller));
   * ```
   */
  handler(
    factory: ZitadelMcpServerFactory,
    options?: CreateMcpHandlerOptions,
  ): (request: Request) => Promise<Response>;

  /**
   * The protected-resource metadata as a JSON response, for the route at
   * {@link ZitadelResource.metadataUrl} when the framework routes it apart from the MCP
   * endpoint. It allows any origin, since browser-based MCP clients read it too.
   *
   * @returns The response.
   *
   * @example
   * ```ts
   * // app/.well-known/oauth-protected-resource/mcp/route.ts
   * export const GET = () => mcp.metadataResponse();
   * ```
   */
  metadataResponse(): Response;

  /**
   * Wraps a tool callback: it checks the caller has the tool's scope, and turns the errors of
   * {@link ZitadelResource.decided} into results an agent can act on. A
   * {@link ZitadelApprovalPending} becomes a result that says an approver for the service must
   * approve, never the person it acts for, with the link to share and the decision id to pass
   * back once it is approved; a {@link ZitadelDenied} becomes an error
   * result. Any other error is thrown on.
   *
   * @param options - The scope the tool needs.
   * @param run - The tool's callback, as `registerTool` takes it.
   * @returns The wrapped callback.
   *
   * @example
   * ```ts
   * server.registerTool(
   *   "refund_order",
   *   { inputSchema: z.object({ order_id: z.string(), decision_id: z.string().optional() }) },
   *   mcp.tool({ scope: "refunds.write" }, async ({ order_id, decision_id }, ctx) => {
   *     const caller = mcp.caller(ctx);
   *     const refund = await zitadel.decided(caller, "refund.create", { order_id }, () =>
   *       payments.refund(order_id),
   *     decision_id ? { decisionId: decision_id } : {});
   *     return { content: [{ type: "text", text: JSON.stringify(refund) }] };
   *   }),
   * );
   * ```
   */
  tool<P extends unknown[]>(
    options: ZitadelToolOptions,
    run: (...params: P) => CallToolResult | Promise<CallToolResult>,
  ): (...params: P) => Promise<CallToolResult>;

  /**
   * The `_meta` of a tool whose calls may wait for a person's approval: pass it as the `_meta`
   * of `registerTool`. A host that speaks MCP Apps (Claude does) then shows the approval view
   * beside the tool's result: the action and its context in plain words, the rule, how many have
   * approved, and an Approve button that opens Zitadel's approval page in the browser, since a
   * passkey cannot run inside a view. The view follows the decision and, once it is granted,
   * tells the agent to call the tool again with the decision id. A host without MCP Apps reads the
   * same result as text. A tool whose calls never wait gains nothing from it: the host would
   * show an empty view beside each result.
   *
   * @example
   * ```ts
   * server.registerTool(
   *   "refund_order",
   *   { inputSchema: z.object({ order_id: z.string() }), _meta: mcp.approvalView },
   *   mcp.tool({ scope: "refunds.write" }, refund),
   * );
   * ```
   */
  readonly approvalView: {
    /**
     * The MCP Apps (`io.modelcontextprotocol/ui`) part of a tool's `_meta`.
     */
    readonly ui: {
      /**
       * The view the host shows beside the tool's results: `ui://zitadel/approval`.
       */
      readonly resourceUri: string;
    };
  };

  /**
   * The caller of a tool call, read from its context. Use it in a tool registered on a server
   * that {@link ZitadelMcp.handler} serves; elsewhere there is none, and it throws.
   *
   * @param ctx - The tool callback's context, its last argument.
   * @returns The caller.
   *
   * @example
   * ```ts
   * const caller = mcp.caller(ctx);
   * ```
   */
  caller(ctx: ServerContext): ZitadelCaller;
}

/**

 * The text result of a tool.

 */
const text = (message: string, isError = false): CallToolResult => ({
  content: [{ type: "text", text: message }],
  ...(isError ? { isError: true } : {}),
});

/**
 * The result of a call that waits for an approval: words the agent acts on, and the approval as
 * structured content, which the approval view renders.
 *
 * @param error - The pending decision.
 * @returns The result.
 */
function pendingResult(error: ZitadelApprovalPending): CallToolResult {
  const { action, context, rule, required, given, expiresAt } = error.approval;
  return {
    ...text(
      `This waits for approval by someone who approves for this service; the person it acts for ` +
        `cannot approve it. Share the link ${error.url} with an approver, and once it is approved ` +
        `call this tool again with decision_id "${error.decisionId}".`,
    ),
    structuredContent: {
      approval: {
        decision_id: error.decisionId,
        url: error.url,
        status: "pending",
        ...(action === undefined ? {} : { action }),
        ...(context === undefined ? {} : { context }),
        ...(rule === undefined ? {} : { rule }),
        ...(required === undefined ? {} : { required }),
        ...(given === undefined ? {} : { given }),
        ...(expiresAt === undefined ? {} : { expires_at: expiresAt }),
      },
    },
  };
}

/**
 * The servers that already serve the approval view, so a factory that hands out one server
 * twice does not register it twice.
 */
const servingApprovals = new WeakSet<McpServer>();

/**
 * Adds the approval view to a server: its resource, and the status tool it reads the decision
 * through, which only a view may call (MCP Apps visibility `app`). The tool reads the decision
 * as `decided` resumes one, for the caller of the request, and runs nothing.
 *
 * @param server - The server.
 * @param zitadel - The resource that reads decisions.
 * @param caller - The caller of the request the server serves.
 */
function serveApprovals(server: McpServer, zitadel: ZitadelResource, caller: ZitadelCaller): void {
  if (servingApprovals.has(server)) {
    return;
  }
  servingApprovals.add(server);
  const ui = { csp: {}, prefersBorder: true };
  server.registerResource(
    "approval",
    approvalViewUri,
    {
      title: "Approval",
      description:
        "An action that waits for a person's approval, and the button that opens the approval page.",
      mimeType: viewMimeType,
      _meta: { ui },
    },
    () => ({
      contents: [
        { uri: approvalViewUri, mimeType: viewMimeType, text: approvalViewHtml, _meta: { ui } },
      ],
    }),
  );
  server.registerTool(
    approvalStatusTool,
    {
      title: "Approval status",
      description:
        "Where a decision that waits for approval stands. Only the approval view calls it.",
      inputSchema: fromJsonSchema<{ decision_id: string }>({
        type: "object",
        properties: { decision_id: { type: "string" } },
        required: ["decision_id"],
      }),
      annotations: { readOnlyHint: true, openWorldHint: false },
      _meta: { ui: { visibility: ["app"] } },
    },
    async ({ decision_id }, ctx) => {
      try {
        const state = await zitadel.readDecision(callerOf(ctx) ?? caller, decision_id);
        return { ...text(JSON.stringify(state)), structuredContent: { ...state } };
      } catch (error) {
        return text(
          error instanceof Error ? error.message : "the decision could not be read",
          true,
        );
      }
    },
  );
}

/**
 * The caller that {@link ZitadelMcp.handler} put in a context's `authInfo`, if any.
 *
 * @param ctx - A tool callback's context.
 * @returns The caller.
 */
function callerOf(ctx: unknown): ZitadelCaller | undefined {
  const extra = (ctx as ServerContext | undefined)?.http?.authInfo?.extra;
  return extra?.zitadelCaller as ZitadelCaller | undefined;
}

/**
 * Makes the MCP glue for a protected MCP server.
 *
 * It takes the resource that `createZitadelResource` made for the MCP server's identifier,
 * and gives the handler of the MCP endpoint, the metadata route, and a wrapper for tools.
 * Needs `@modelcontextprotocol/server` 2.4 or later.
 *
 * @param zitadel - The resource of the MCP server.
 * @returns The glue.
 *
 * @example
 * ```ts
 * import { McpServer } from "@modelcontextprotocol/server";
 * import { createZitadelResource } from "@zitadel/sdk-resource";
 * import { zitadelMcp } from "@zitadel/sdk-resource/mcp";
 * import { z } from "zod";
 *
 * const zitadel = createZitadelResource({
 *   issuer: process.env.ZITADEL_ISSUER!,
 *   resource: "https://shop.example/mcp",
 *   scopes: ["orders.read"],
 * });
 * const mcp = zitadelMcp(zitadel);
 *
 * export const POST = mcp.handler((caller) => {
 *   const server = new McpServer({ name: "shop", version: "1.0.0" });
 *   server.registerTool(
 *     "list_orders",
 *     { description: "The user's orders", inputSchema: z.object({}) },
 *     mcp.tool({ scope: "orders.read" }, async () => ({
 *       content: [{ type: "text", text: JSON.stringify(await listOrders(caller.userId)) }],
 *     })),
 *   );
 *   return server;
 * });
 * ```
 */
export function zitadelMcp(zitadel: ZitadelResource): ZitadelMcp {
  const metadataPath = new URL(zitadel.metadataUrl()).pathname;

  const metadataResponse = (): Response =>
    Response.json(zitadel.metadata(), { headers: { "access-control-allow-origin": "*" } });

  return {
    handler(factory, options) {
      const mcp = createMcpHandler((ctx) => {
        const caller = callerOf({ http: { authInfo: ctx.authInfo } });
        if (caller === undefined) {
          throw new Error("[zitadel] the MCP request reached the server without a caller");
        }
        return Promise.resolve(factory(caller)).then((server) => {
          serveApprovals(server, zitadel, caller);
          return server;
        });
      }, options);
      return async (request) => {
        if (request.method === "GET" && new URL(request.url).pathname === metadataPath) {
          return metadataResponse();
        }
        let caller: ZitadelCaller;
        try {
          caller = await zitadel.verify(request);
        } catch (error) {
          if (error instanceof ZitadelUnauthorized) {
            return zitadel.unauthorized(error.presented ? { error: "invalid_token" } : {});
          }
          throw error;
        }
        return mcp.fetch(request, {
          authInfo: {
            token: caller.token,
            clientId: caller.clientId,
            scopes: [...caller.scopes],
            resourceMetadataUrl: zitadel.metadataUrl(),
            extra: { zitadelCaller: caller },
          },
        });
      };
    },

    metadataResponse,

    approvalView: { ui: { resourceUri: approvalViewUri } },

    tool(options, run) {
      return async (...params) => {
        if (options.scope !== undefined) {
          const caller = callerOf(params.at(-1));
          if (!caller?.scopes.includes(options.scope)) {
            return text(
              `This connection lacks the scope ${options.scope}. Connect again and grant it.`,
              true,
            );
          }
        }
        try {
          return await run(...params);
        } catch (error) {
          if (error instanceof ZitadelApprovalPending) {
            return pendingResult(error);
          }
          if (error instanceof ZitadelDenied) {
            return text(
              `Refused by the rules of this service${error.rule ? ` (rule ${error.rule})` : ""}.`,
              true,
            );
          }
          throw error;
        }
      };
    },

    caller(ctx) {
      const caller = callerOf(ctx);
      if (caller === undefined) {
        throw new Error("[zitadel] this tool call did not come through zitadelMcp's handler");
      }
      return caller;
    },
  };
}
