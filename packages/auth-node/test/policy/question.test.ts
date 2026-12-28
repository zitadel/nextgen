import { createMcpHandler, McpServer } from "@modelcontextprotocol/server";
import { ZitadelAuth } from "../../src/auth.ts";
import { ZitadelAudience, ZitadelResourceUrl } from "../../src/identifier/identifier.ts";
import { ZitadelMcpEndpoint } from "../../src/policy/endpoint.ts";
import type { ZitadelUrlQuestion } from "../../src/policy/question.ts";
import { ZitadelFakeIssuer, ZitadelFakeUser } from "../../src/testkit/index.ts";
import { fakeSigner } from "../../src/testkit/fakes.ts";
import { ZitadelMemoryCache } from "../../src/port/port.ts";

class OtherIssuer extends ZitadelFakeIssuer {
  static async at(issuer: string): Promise<OtherIssuer> {
    return new OtherIssuer(await fakeSigner(), issuer);
  }
}

const url = "https://mcp.example.com/mcp";
async function setup(
  question: Partial<ZitadelUrlQuestion> = {},
  options: { readonly issuer?: ZitadelFakeIssuer; readonly cache?: ZitadelMemoryCache } = {},
) {
  const issuer = options.issuer ?? (await ZitadelFakeIssuer.create());
  const auth = new ZitadelAuth(issuer.config(), {
    fetch: issuer.fetch,
    clock: issuer.clock,
    ...(options.cache && { cache: options.cache }),
  });
  const gate: ZitadelMcpEndpoint = new ZitadelMcpEndpoint(
    auth,
    createMcpHandler(() => {
      const server = new McpServer({ name: "todos", version: "1" });
      server.registerTool("connect", {}, async (ctx) => {
        const state = await gate.askUrl(ctx, {
          path: "/connect/google",
          message: "Connect first.",
          ...question,
        });
        return state.answered ? { content: [{ type: "text", text: "connected" }] } : state.result;
      });
      return server;
    }),
    {
      resourceUrl: ZitadelResourceUrl.from(url),
      audiences: [ZitadelAudience.from(issuer.clientId)],
    },
  );
  const call = async (capabilities: object = { elicitation: { url: {} } }) => {
    const response = await gate.fetch(
      new Request(url, {
        method: "POST",
        headers: {
          "content-type": "application/json",
          accept: "application/json, text/event-stream",
          authorization: `Bearer ${await issuer.token({ sub: "ada" })}`,
          "mcp-protocol-version": "2026-07-28",
          "mcp-method": "tools/call",
          "mcp-name": "connect",
        },
        body: JSON.stringify({
          jsonrpc: "2.0",
          id: 1,
          method: "tools/call",
          params: {
            name: "connect",
            arguments: {},
            _meta: {
              "io.modelcontextprotocol/protocolVersion": "2026-07-28",
              "io.modelcontextprotocol/clientInfo": { name: "c", version: "1" },
              "io.modelcontextprotocol/clientCapabilities": capabilities,
            },
          },
        }),
      }),
    );
    const text = await response.text();
    const data = text.startsWith("{") ? text : (/^data: (.*)$/m.exec(text)?.[1] ?? "");
    return JSON.parse(data).result as Record<string, never>;
  };
  const link = async (): Promise<string> =>
    ((await call()) as unknown as { inputRequests: { url: { params: { url: string } } } })
      .inputRequests.url.params.url;
  const open = async (address: string, user: string) => {
    const fake = ZitadelFakeUser.named(user);
    const request = await fake.request("GET", new URL(address).pathname, issuer.clock);
    return gate.urlAnswer(new Request(address, { headers: request.headers }));
  };
  return { gate, issuer, call, link, open };
}

describe("AskURL", () => {
  it("asks with a link, and takes the answer of that user once", async () => {
    const { call, link, open } = await setup();
    const address = await link();
    expect(address).toMatch(/^https:\/\/mcp\.example\.com\/connect\/google\?question=/);
    await (await open(address, "ada")).complete();
    await expect(call()).resolves.toMatchObject({ content: [{ text: "connected" }] });
    await expect(call()).resolves.toMatchObject({ resultType: "input_required" });
  });

  it("refuses another user, a changed link and an old question", async () => {
    const { link, open, issuer } = await setup();
    const address = await link();
    await expect(open(address, "eve")).rejects.toMatchObject({ code: "permission_missing" });
    await expect(open(`${address}x`, "ada")).rejects.toMatchObject({ code: "callback_invalid" });
    issuer.clock.advance(601);
    await expect(open(address, "ada")).rejects.toMatchObject({ code: "callback_invalid" });
  });

  it("keeps the answer of one issuer from answering the other", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const cache = new ZitadelMemoryCache({ clock: issuer.clock });
    const first = await setup({}, { issuer, cache });
    const other = await OtherIssuer.at("https://other.example.com");
    const second = await setup({}, { issuer: other, cache });
    await (await first.open(await first.link(), "ada")).complete();
    await expect(first.call()).resolves.toMatchObject({ content: [{ text: "connected" }] });
    await expect(second.call()).resolves.toMatchObject({ resultType: "input_required" });
  });

  it("gives the link as text to a client that cannot open one", async () => {
    const { call } = await setup();
    await expect(call({})).resolves.toMatchObject({
      isError: true,
      content: [{ text: expect.stringContaining("/connect/google?question=") }],
    });
  });

  it.each([
    { path: "https://evil.example/x" },
    { path: "//evil.example/x" },
    { message: "" },
    { ttlSeconds: 3601 },
  ])("refuses %j", async (question) => {
    const { call } = await setup(question);
    await expect(call()).resolves.toMatchObject({ isError: true });
  });
});
