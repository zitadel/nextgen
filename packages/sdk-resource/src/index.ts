/**
 * The server half of an API or MCP server that Zitadel protects: verify the access tokens
 * clients bring, answer those without one, serve the API's protected-resource metadata, ask
 * Zitadel's decisions and check their receipts.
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
  ZitadelInvalidReceipt,
  ZitadelUnauthorized,
} from "./errors";
export type { ZitadelReceipt, ZitadelVerifyReceiptOptions } from "./receipt";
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
