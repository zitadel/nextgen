/**
 * The server half of an API or MCP server that Zitadel protects: verify the access tokens
 * clients bring, answer those without one, and serve the API's protected-resource metadata.
 *
 * Start with {@link createZitadelResource}. The `./mcp` entry wires it into the TypeScript MCP
 * SDK.
 *
 * @packageDocumentation
 */

export {
  type ZitadelApprovalDetails,
  ZitadelApprovalPending,
  ZitadelDenied,
  ZitadelUnauthorized,
} from "./errors";
export {
  createZitadelResource,
  type ZitadelActor,
  type ZitadelCaller,
  type ZitadelDecideOptions,
  type ZitadelDecisionContext,
  type ZitadelDecisionState,
  type ZitadelResource,
  type ZitadelResourceOptions,
  type ZitadelUnauthorizedOptions,
} from "./resource";
