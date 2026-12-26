import { SUPPORTED_PROTOCOL_VERSIONS } from "@modelcontextprotocol/server";

import { aiCatalog, protocolVersions, serverCard } from "../../src/mcp/card.ts";

const url = "https://mcp.example.com/mcp";
const card = { name: "com.example/todos", version: "1", description: "Todos." };

describe("serverCard", () => {
  it("describes the endpoint and nothing about its tools", async () => {
    const response = await serverCard(url, card)(new Request(`${url}/server-card`));
    expect(response.headers.get("access-control-allow-origin")).toBe("*");
    const body = (await response.json()) as Record<string, unknown>;
    expect(body).toEqual({
      ...card,
      remotes: [{ type: "streamable-http", url, supportedProtocolVersions: protocolVersions }],
    });
  });

  it("names versions that the SDK serves", () => {
    for (const version of protocolVersions.filter((one) => one !== "2026-07-28")) {
      expect(SUPPORTED_PROTOCOL_VERSIONS).toContain(version);
    }
  });

  it("takes only GET and HEAD", async () => {
    const response = await serverCard(url, card)(new Request(url, { method: "POST" }));
    expect(response.status).toBe(405);
  });

  it.each(["name", "version", "description"])("needs a %s", (field) => {
    expect(() => serverCard(url, { ...card, [field]: "" })).toThrow("config_invalid (serverCard)");
  });
});

describe("aiCatalog", () => {
  it("lists the cards", async () => {
    const response = await aiCatalog([new URL(`${url}/server-card`)])(new Request(url));
    await expect(response.json()).resolves.toMatchObject({
      entries: [{ url: `${url}/server-card` }],
    });
  });
});
