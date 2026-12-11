import { MCP_CONFIG_FILE, mcpEndpointOf, upsertMcpServer } from "@/lib/project/mcp-client";
import type { FileOp } from "./file-writer/types";

/**
 * @param server - The server setup created the project on.
 * @returns The edit that configures the endpoint for an MCP client, or none
 * for a server without one.
 */
export function mcpClientOps(server: string): FileOp[] {
  const url = mcpEndpointOf(server);
  if (url === undefined) {
    return [];
  }
  return [
    {
      kind: "edit",
      path: MCP_CONFIG_FILE,
      edit: (source) => {
        return upsertMcpServer(source, url);
      },
    },
  ];
}
