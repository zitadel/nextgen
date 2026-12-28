import { isSecureUrl, parseServerMetadata, ZitadelDiscovery } from "../../src/metadata/metadata.ts";
import { createServices } from "../../src/port/port.ts";
import { ZitadelFakeIssuer } from "../../src/testkit/issuer.ts";

type MetadataCase = { name: string; issuer: string; document: unknown; error: string | null };

describe("DiscoverCachesAndFallsBack", () => {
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
});

describe("ParseRefusals", () => {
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

  it.each([
    ["localhost", true],
    ["127.0.0.1", true],
    ["[::1]", true],
    ["127.0.0.2", false],
    ["app.localhost", false],
  ])("takes http on %s: %s", (host, accepted) => {
    expect(isSecureUrl(`http://${host}/`)).toBe(accepted);
  });

  it.each([
    [{ issuer: "https://id.example.com/" }, "issuer_mismatch"],
    [{ issuer: "https://id.example.com", token_endpoint: "http://evil.example" }, "server_refused"],
    ["nope", "server_refused"],
  ] as const)("refuses the document %j", (document, code) => {
    expect(() => parseServerMetadata(document, "https://id.example.com")).toThrow(code);
  });
});

describe("DocumentRoundTrip", () => {
  // Node keeps the document of the server itself, so the cache is the round trip.
  it("reads its cached document as the one of the server", async () => {
    const document = {
      issuer: "https://id.example.com",
      token_endpoint: "https://id.example.com/token",
      jwks_uri: "https://id.example.com/keys",
    };
    const services = createServices({ fetch: async () => Response.json(document) });
    const put = vi.spyOn(services.cache, "put");
    const read = await new ZitadelDiscovery(services).discover(document.issuer);
    const stored = String(put.mock.calls[0]?.[1]);
    expect(stored).toBe(JSON.stringify(document));
    expect(parseServerMetadata(JSON.parse(stored), document.issuer)).toEqual(read);
  });
});

const metadata = (
  {
    cases: [
      {
        name: "v4",
        issuer: "https://zitadel.example.com",
        document: {
          issuer: "https://zitadel.example.com",
          authorization_endpoint: "https://zitadel.example.com/oauth/v2/authorize",
          token_endpoint: "https://zitadel.example.com/oauth/v2/token",
          jwks_uri: "https://zitadel.example.com/oauth/v2/keys",
          introspection_endpoint: "https://zitadel.example.com/oauth/v2/introspect",
          end_session_endpoint: "https://zitadel.example.com/oidc/v1/end_session",
        },
        error: null,
      },
      {
        name: "v5",
        issuer: "https://zitadel.example.com/project",
        document: {
          issuer: "https://zitadel.example.com/project",
          authorization_endpoint: "https://zitadel.example.com/project/oauth/v2/authorize",
          token_endpoint: "https://zitadel.example.com/project/oauth/v2/token",
          jwks_uri: "https://zitadel.example.com/project/oauth/v2/keys",
          authorization_response_iss_parameter_supported: true,
          client_id_metadata_document_supported: true,
          code_challenge_methods_supported: ["S256"],
        },
        error: null,
      },
      {
        name: "loopback",
        issuer: "http://localhost:8080",
        document: {
          issuer: "http://localhost:8080",
          authorization_endpoint: "http://localhost:8080/oauth/v2/authorize",
          token_endpoint: "http://localhost:8080/oauth/v2/token",
          jwks_uri: "http://localhost:8080/oauth/v2/keys",
        },
        error: null,
      },
      {
        name: "other issuer",
        issuer: "https://zitadel.example.com",
        document: {
          issuer: "https://zitadel.example.com/",
          authorization_endpoint: "https://zitadel.example.com//oauth/v2/authorize",
          token_endpoint: "https://zitadel.example.com//oauth/v2/token",
          jwks_uri: "https://zitadel.example.com//oauth/v2/keys",
        },
        error: "issuer_mismatch",
      },
      {
        name: "plain endpoint",
        issuer: "https://zitadel.example.com",
        document: {
          issuer: "https://zitadel.example.com",
          authorization_endpoint: "https://zitadel.example.com/oauth/v2/authorize",
          token_endpoint: "http://zitadel.example.com/token",
          jwks_uri: "https://zitadel.example.com/oauth/v2/keys",
        },
        error: "server_refused",
      },
      {
        name: "not an object",
        issuer: "https://zitadel.example.com",
        document: [1],
        error: "server_refused",
      },
    ],
  } as { cases: MetadataCase[] }
).cases;

describe("MetadataVectors", () => {
  it.each(metadata)("$name", (one) => {
    let code: string | null = null;
    try {
      parseServerMetadata(one.document, one.issuer);
    } catch (error) {
      code = (error as { code: string }).code;
    }
    expect(code).toBe(one.error);
  });
});

describe("AServerThatIsDownIsNotARefusal", () => {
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
