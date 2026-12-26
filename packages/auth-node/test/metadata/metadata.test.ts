import { readFileSync } from "node:fs";
import { isSecureUrl, parseServerMetadata, ZitadelDiscovery } from "../../src/metadata/metadata.ts";
import { createServices } from "../../src/port/port.ts";
import { ZitadelFakeIssuer } from "../../src/testkit/testkit.ts";

describe("parseServerMetadata", () => {
  it("drops addresses that are not secure", () => {
    const found = parseServerMetadata(
      { issuer: "i", token_endpoint: "https://a/t", jwks_uri: "http://evil.example/k" },
      "i",
    );
    expect(found.tokenEndpoint).toBe("https://a/t");
    expect(found.keysUrl).toBeUndefined();
  });

  it("refuses another issuer and a missing token address", () => {
    expect(() => parseServerMetadata({ issuer: "x" }, "i")).toThrow("issuer_mismatch");
    expect(() => parseServerMetadata({ issuer: "i" }, "i")).toThrow("server_refused");
  });

  it("allows http only on loopback", () => {
    expect(isSecureUrl("http://localhost:1")).toBe(true);
    expect(isSecureUrl("http://a.example")).toBe(false);
  });
});

describe("ZitadelDiscovery", () => {
  it("reads the document once", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const discovery = new ZitadelDiscovery(createServices({ fetch: issuer.fetch }));
    await discovery.discover(issuer.issuer);
    await expect(discovery.discover(issuer.issuer)).resolves.toMatchObject({
      issuer: issuer.issuer,
    });
    expect(issuer.requests).toHaveLength(1);
  });

  it("falls back to the RFC 8414 address", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    issuer.answers.set(
      "/.well-known/openid-configuration",
      () => new Response(null, { status: 404 }),
    );
    issuer.answers.set("/.well-known/oauth-authorization-server", () =>
      Response.json({ issuer: issuer.issuer, token_endpoint: `${issuer.issuer}/token` }),
    );
    const discovery = new ZitadelDiscovery(createServices({ fetch: issuer.fetch }));
    await expect(discovery.discover(issuer.issuer)).resolves.toBeDefined();
  });

  it.each([
    [500, "server_unavailable"],
    [404, "server_refused"],
  ])("maps the status %s", async (status, code) => {
    const fetch = async () => new Response(null, { status });
    const discovery = new ZitadelDiscovery(createServices({ fetch }));
    await expect(discovery.discover("https://a.example")).rejects.toMatchObject({ code });
  });

  it("reports an outage although the second address is unknown", async () => {
    const fetch = async (input: RequestInfo | URL) =>
      new Response(null, { status: String(input).includes("openid") ? 503 : 404 });
    const discovery = new ZitadelDiscovery(createServices({ fetch }));
    await expect(discovery.discover("https://a.example")).rejects.toMatchObject({
      code: "server_unavailable",
    });
  });

  it("maps a network failure", async () => {
    const fetch = async () => Promise.reject(new TypeError("offline"));
    const discovery = new ZitadelDiscovery(createServices({ fetch }));
    await expect(discovery.discover("https://a.example")).rejects.toMatchObject({
      code: "server_unavailable",
    });
  });
});

const vectors = <T>(name: string): T =>
  JSON.parse(
    readFileSync(new URL(`../../../auth-testdata/vectors/${name}.json`, import.meta.url), "utf8"),
  ) as T;

type MetadataCase = { name: string; issuer: string; document: unknown; error: string | null };

describe("the shared metadata vectors", () => {
  it.each(vectors<{ cases: MetadataCase[] }>("metadata").cases)("$name", (one) => {
    let code: string | null = null;
    try {
      parseServerMetadata(one.document, one.issuer);
    } catch (error) {
      code = (error as { code: string }).code;
    }
    expect(code).toBe(one.error);
  });
});
