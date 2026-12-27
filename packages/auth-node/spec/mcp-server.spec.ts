import { createMcpHandler, McpServer } from "@modelcontextprotocol/server";

import { ZitadelResourceUrl } from "../src/identifier/identifier.ts";
import { create } from "../src/policy/policy.ts";
import { ZitadelMcpEndpoint } from "../src/policy/endpoint.ts";
import { api, application } from "./fixture.ts";

describe("a protected MCP server", () => {
  it("refuses a call without a token and names its login server", async () => {
    await using app = await application("zitadel");
    const endpoint = new ZitadelMcpEndpoint(
      app.auth,
      createMcpHandler(() => new McpServer({ name: "todos", version: "1" })),
      { resourceUrl: ZitadelResourceUrl.from("https://mcp.example.com/mcp") },
    );
    const response = await endpoint.fetch(
      new Request("https://mcp.example.com/mcp", {
        method: "POST",
        headers: {
          "content-type": "application/json",
          accept: "application/json, text/event-stream",
        },
        body: JSON.stringify({
          jsonrpc: "2.0",
          id: 1,
          method: "tools/call",
          params: { name: "add" },
        }),
      }),
    );
    expect(response.status).toBe(401);
    expect(response.headers.get("www-authenticate")).toContain("resource_metadata=");
  });

  it.each([
    ["add", 200],
    ["wipe", 403],
  ])("answers an admin that calls %s with %i", async (name, status) => {
    await using app = await application("zitadel");
    const url = api;
    const endpoint = new ZitadelMcpEndpoint(
      app.auth,
      createMcpHandler(() => {
        const server = new McpServer({ name: "todos", version: "1" });
        const done = async () => ({ content: [{ type: "text" as const, text: "done" }] });
        server.registerTool("add", {}, done);
        server.registerTool("wipe", { _meta: create({ roles: ["owner"] }) }, done);
        return server;
      }),
      { resourceUrl: ZitadelResourceUrl.from(url) },
    );
    const token = await app.auth.tokens.service({ resource: ZitadelResourceUrl.from(url) }).token();
    const response = await endpoint.fetch(
      new Request(url, {
        method: "POST",
        headers: {
          authorization: `Bearer ${token.reveal()}`,
          "content-type": "application/json",
          accept: "application/json, text/event-stream",
        },
        body: JSON.stringify({ jsonrpc: "2.0", id: 1, method: "tools/call", params: { name } }),
      }),
    );
    expect(response.status).toBe(status);
  });
});

describe("a call that the MCP server refuses", () => {
  async function send(headers: Record<string, string>, host = "orders.example.com") {
    await using app = await application("zitadel");
    const endpoint = new ZitadelMcpEndpoint(
      app.auth,
      createMcpHandler(() => new McpServer({ name: "todos", version: "1" })),
      { resourceUrl: ZitadelResourceUrl.from(api) },
    );
    const request = new Request(`https://${host}`, {
      method: "POST",
      headers: { "content-type": "application/json", ...headers },
      body: JSON.stringify({ jsonrpc: "2.0", id: 1, method: "tools/call", params: { name: "a" } }),
    });
    return (await endpoint.fetch(request)).status;
  }

  it("refuses a token that is not one", async () => {
    await expect(send({ authorization: "Bearer nonsense" })).resolves.toBe(401);
  });

  it("refuses a request for another host", async () => {
    await expect(send({}, "evil.example.com")).resolves.toBeGreaterThanOrEqual(400);
  });
});
