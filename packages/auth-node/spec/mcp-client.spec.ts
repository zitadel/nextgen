import { ZitadelResourceUrl } from "../src/identifier/identifier.ts";
import { ZitadelMcpClient } from "../src/client/client.ts";
import { ZitadelMcpEndpoint } from "../src/policy/endpoint.ts";
import { api, application } from "./fixture.ts";

describe("a client of an MCP server", () => {
  it("refuses a server with a private address", async () => {
    await using app = await application("zitadel");
    const client = new ZitadelMcpClient(app.auth);
    await expect(
      client.connect(ZitadelResourceUrl.from("https://127.0.0.1/mcp"), { owner: "ada" }),
    ).rejects.toHaveProperty("code");
  });

  it("logs in and reaches a protected server", async () => {
    const url = api;
    let endpoint: ZitadelMcpEndpoint | undefined;
    await using app = await application("zitadel", {
      allowedPrivateHosts: ["orders.example.com", "localhost", "127.0.0.1"],
      // The MCP server has no network address: its requests stay in this process.
      fetch: async (input, init) => {
        const request = new Request(input, init);
        return new URL(request.url).host === "orders.example.com"
          ? (endpoint as ZitadelMcpEndpoint).fetch(request)
          : fetch(request);
      },
    });
    endpoint = new ZitadelMcpEndpoint(
      app.auth,
      { fetch: async () => new Response("reached") },
      { resourceUrl: ZitadelResourceUrl.from(url) },
    );
    const client = new ZitadelMcpClient(app.auth, {
      appClientServers: [new URL(url).origin],
    });
    const loginUrl = await client.connect(ZitadelResourceUrl.from(url), { owner: "ada" }).then(
      () => undefined,
      (error: { details: { loginUrl: URL } }) => error.details.loginUrl,
    );
    const answer = await app.browser.get((loginUrl as URL).href, false);
    await client.finish(new Request(answer.headers.get("location") as string), { owner: "ada" });
    const mcpFetch = await client.connect(ZitadelResourceUrl.from(url), { owner: "ada" });
    expect(await (await mcpFetch(url)).text()).toBe("reached");
  });
});

describe("a login server that a client refuses", () => {
  it("refuses one that is not allowed", async () => {
    await using app = await application("zitadel", {
      allowedPrivateHosts: ["orders.example.com", "localhost", "127.0.0.1"],
      fetch: async (input, init) => {
        const request = new Request(input, init);
        if (new URL(request.url).host !== "orders.example.com") {
          return fetch(request);
        }
        return request.url.includes("oauth-protected-resource")
          ? Response.json({ resource: api, authorization_servers: ["https://other.example.com"] })
          : new Response(null, { status: 401 });
      },
    });
    const client = new ZitadelMcpClient(app.auth, {
      allowedIssuers: [app.auth.config.issuer],
    });
    await expect(
      client.connect(ZitadelResourceUrl.from(api), { owner: "ada" }),
    ).rejects.toMatchObject({ code: "issuer_not_allowed" });
  });
});
