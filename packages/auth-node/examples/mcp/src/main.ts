import { createServer as createHttpServer } from "node:http";

import { createMcpHandler, McpServer } from "@modelcontextprotocol/server";
import { ZitadelAuth, ZitadelAuthConfig } from "@zitadel/auth";
import { ZitadelResourceUrl } from "@zitadel/auth/identifier";
import { rule, ZitadelMcpGate } from "@zitadel/auth/mcp";
import { toNodeHandler } from "@zitadel/auth/node";

function createServer(): McpServer {
  const server = new McpServer({ name: "todos", version: "1" });
  server.registerTool("delete_todo", { _meta: rule({ roles: ["admin"] }) }, async () => ({
    content: [{ type: "text" as const, text: "deleted" }],
  }));
  return server;
}

const auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(process.env));
const gate = new ZitadelMcpGate(auth, createMcpHandler(createServer), {
  resourceUrl: ZitadelResourceUrl.from("http://localhost:3000/mcp"),
});

createHttpServer(toNodeHandler((request) => gate.fetch(request))).listen(3000);
