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
  type McpServer,
  type ServerContext,
} from "@modelcontextprotocol/server";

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
   * {@link ZitadelApprovalPending} becomes a result that says a person must approve, with the
   * URL and the decision id to pass back once they have; a {@link ZitadelDenied} becomes an error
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
        return factory(caller);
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
            return text(
              `A person must approve this first. Ask the user to approve it at ${error.url}, ` +
                `then call this tool again with decision_id "${error.decisionId}".`,
            );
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
