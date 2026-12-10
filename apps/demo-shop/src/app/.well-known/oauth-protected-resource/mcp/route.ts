import { mcp } from "@/lib/zitadel";

/** RFC 9728 metadata of Shop's MCP server: an MCP client learns here which issuer to sign in with. */
export const GET = () => mcp.metadataResponse();
