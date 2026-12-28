import dns from "node:dns";
import { ZitadelAuth } from "../../src/auth.ts";
import { ZitadelSealer } from "../../src/credential/credential.ts";
import type { ZitadelAuthError } from "../../src/failure/failure.ts";
import { ZitadelResourceUrl, ZitadelScope } from "../../src/identifier/identifier.ts";
import { ZitadelMcpClient, type ZitadelMcpClientOptions } from "../../src/client/client.ts";
import { ZitadelMemoryTokenStore } from "../../src/client/store.ts";
import { ZitadelFakeIssuer } from "../../src/testkit/index.ts";

const server = ZitadelResourceUrl.from("https://mcp.example.com/mcp");
const metadataUrl = "https://mcp.example.com/.well-known/oauth-protected-resource/mcp";
async function setup(
  options: ZitadelMcpClientOptions & { allowedPrivateHosts?: string[] } = {},
  extra: Record<string, unknown> = {},
  published: string = server,
  offered: readonly unknown[] = ["a"],
) {
  const issuer = await ZitadelFakeIssuer.create();
  const answers: Response[] = [];
  const sent: Request[] = [];
  const fetch: typeof globalThis.fetch = async (input, init) => {
    const request = new Request(input, init);
    const url = new URL(request.url);
    if (url.href === metadataUrl) {
      return Response.json({
        resource: published,
        authorization_servers: [issuer.issuer],
        scopes_supported: offered,
      });
    }
    if (url.origin === "https://mcp.example.com") {
      sent.push(request);
      if (!request.headers.has("authorization")) {
        const header = `Bearer resource_metadata="${metadataUrl}"`;
        return new Response(null, { status: 401, headers: { "www-authenticate": header } });
      }
      return answers.shift() ?? new Response("ok");
    }
    if (url.pathname === "/.well-known/oauth-authorization-server") {
      return Response.json({
        issuer: issuer.issuer,
        authorization_endpoint: `${issuer.issuer}/authorize`,
        token_endpoint: `${issuer.issuer}/token`,
        code_challenge_methods_supported: ["S256"],
        scopes_supported: ["offline_access"],
        ...extra,
      });
    }
    return issuer.fetch(request);
  };
  // The test hosts have no address, so they are named as allowed.
  const { allowedPrivateHosts = ["mcp.example.com", "issuer.example.com"], ...rest } = options;
  const auth = new ZitadelAuth(issuer.config(), {
    fetch,
    clock: issuer.clock,
    allowedPrivateHosts,
  });
  const store = new ZitadelMemoryTokenStore({ clock: issuer.clock });
  const stored = vi.spyOn(store, "put");
  const client = new ZitadelMcpClient(auth, {
    store,
    appClientServers: ["https://mcp.example.com"],
    ...rest,
  });
  const loginUrl = async (work: Promise<unknown>): Promise<URL> => {
    const error = (await work.catch((failure: unknown) => failure)) as ZitadelAuthError;
    expect(error.code).toBe("login_required");
    return (error.details as { loginUrl: URL }).loginUrl;
  };
  const callback = (url: URL, query = "code=c") =>
    new Request(
      `https://app.example.com/auth/callback?${query}&state=${url.searchParams.get("state")}`,
    );
  const login = async () => {
    const url = await loginUrl(client.connect(server, { owner: "ada" }));
    await client.finish(callback(url), { owner: "ada" });
    return client.connect(server, { owner: "ada" });
  };
  return { issuer, client, answers, sent, loginUrl, callback, login, auth, stored };
}

afterEach(() => vi.restoreAllMocks());

describe("ConnectLogsInAndCallsTheServer", () => {
  it("asks for a login with PKCE, resource and the scopes of the server", async () => {
    const { client, loginUrl } = await setup();
    const url = await loginUrl(client.connect(server, { owner: "ada" }));
    expect(url.searchParams.get("resource")).toBe(server);
    expect(url.searchParams.get("code_challenge_method")).toBe("S256");
    expect(url.searchParams.get("scope")).toBe("a offline_access");
    expect(url.searchParams.get("client_id")).toBe("client-1");
  });

  it("sends the token of the owner after the login", async () => {
    const { login, sent, issuer } = await setup();
    const fetch = await login();
    await expect((await fetch(server)).text()).resolves.toBe("ok");
    expect(sent.at(-1)?.headers.get("authorization")).toMatch(/^Bearer /);
    expect(issuer.requests.find((one) => one.url.pathname === "/token")?.body.get("resource")).toBe(
      server,
    );
  });

  it("completes a login once, and only for its owner", async () => {
    const { client, loginUrl, callback } = await setup();
    const url = await loginUrl(client.connect(server, { owner: "ada" }));
    await expect(client.finish(callback(url), { owner: "eve" })).rejects.toMatchObject({
      code: "callback_invalid",
    });
    await expect(client.finish(callback(url), { owner: "ada" })).rejects.toMatchObject({
      code: "callback_invalid",
    });
  });

  it("refuses an answer of another issuer", async () => {
    const { client, loginUrl, callback } = await setup();
    const url = await loginUrl(client.connect(server, { owner: "ada" }));
    const answer = callback(url, "code=c&iss=https://evil.example");
    await expect(client.finish(answer, { owner: "ada" })).rejects.toMatchObject({
      code: "issuer_mismatch",
    });
  });

  it("have the form and the keys that all libraries share", async () => {
    const { auth, stored, login } = await setup();
    await login();
    const sealer = new ZitadelSealer(auth.config.secrets ?? []);
    const records = await Promise.all(
      stored.mock.calls.map(async ([key, value]) => {
        expect(key).toMatch(/^zitadel:mcp:[0-9a-f]{64}$/);
        return JSON.parse((await sealer.open("mcp-client", value)) as string) as object;
      }),
    );
    const shared = { owner: "ada", server, issuer: auth.config.issuer };
    expect(records[0]).toMatchObject({ ...shared, verifier: expect.any(String) });
    expect(records[1]).toMatchObject({
      ...shared,
      clientId: auth.config.clientId,
      access: expect.any(String),
      expires: expect.any(Number),
    });
    expect(records[1]).not.toHaveProperty("verifier");
  });

  it("sends a token of the client credentials grant", async () => {
    const { issuer, client, sent } = await setup();
    const call = await client.connectService(server);
    expect((await call(server)).status).toBe(200);
    const token = issuer.requests.find((one) => one.url.pathname === "/token");
    expect(token?.body.get("grant_type")).toBe("client_credentials");
    expect(sent.at(-1)?.headers.get("authorization")).toMatch(/^Bearer /);
  });

  it.each<[string, ZitadelMcpClientOptions, string]>([
    ["no reserved scope by default", {}, "a b c"],
    [
      "only the listed server scopes",
      { serverScopes: [ZitadelScope.from("b"), ZitadelScope.from("team:t")] },
      "b team:t",
    ],
    ["no server scope for an empty list", { serverScopes: [] }, ""],
  ])("takes %s", async (_name, options, expected) => {
    const offered = [
      "a b",
      "urn:zitadel:iam:org:project:id:x:aud",
      "URN:Zitadel:x",
      "team:t",
      "c IdP:g",
      7,
    ];
    const { client, loginUrl, issuer } = await setup(options, {}, server, offered);
    const url = await loginUrl(client.connect(server, { owner: "ada" }));
    expect(url.searchParams.get("scope")).toBe(`${expected} offline_access`.trim());
    await client.connectService(server).then((call) => call(server));
    const grant = issuer.requests.find(
      (one) => one.body.get("grant_type") === "client_credentials",
    );
    expect(grant?.body.get("scope") ?? "").toBe(expected);
  });
});

describe("TheTokenStaysBelowTheServerAddress", () => {
  it("never sends the token elsewhere", async () => {
    const { login } = await setup();
    const fetch = await login();
    await expect(fetch("https://evil.example/mcp")).rejects.toMatchObject({
      code: "config_invalid",
    });
    await expect(fetch("https://mcp.example.com/mcpx")).rejects.toMatchObject({
      code: "config_invalid",
    });
  });

  it.each(["..%2fadmin", "%2e%2e%2fadmin", "..%5Cadmin", "a%2Fb"])(
    "never sends the token to the encoded path %s",
    async (path) => {
      const { login } = await setup();
      const fetch = await login();
      await expect(fetch(`${server}/${path}`)).rejects.toMatchObject({ code: "config_invalid" });
    },
  );

  it("takes a server that publishes its address with the default port", async () => {
    const { client, loginUrl } = await setup({}, {}, "https://mcp.example.com:443/mcp");
    await expect(loginUrl(client.connect(server, { owner: "ada" }))).resolves.toBeDefined();
  });

  it.each(["https://mcp.example.com:8443/mcp", "not an address"])(
    "refuses a server that publishes the address %s",
    async (published) => {
      const { client } = await setup({}, {}, published);
      await expect(client.connect(server, { owner: "ada" })).rejects.toMatchObject({
        code: "server_refused",
      });
    },
  );

  it("sends the token to no other address", async () => {
    const { client } = await setup();
    const call = await client.connectService(server);
    await expect(call("https://other.example.com/")).rejects.toMatchObject({
      code: "config_invalid",
    });
  });
});

describe("RenewalAndStepUps", () => {
  it("renews before expiry and after invalid_token", async () => {
    const { login, issuer, answers } = await setup();
    const fetch = await login();
    issuer.clock.advance(280);
    await fetch(server);
    answers.push(
      new Response(null, {
        status: 401,
        headers: { "www-authenticate": 'Bearer error="invalid_token"' },
      }),
    );
    await expect((await fetch(server)).text()).resolves.toBe("ok");
    const grants = issuer.requests.filter((one) => one.body.get("grant_type") === "refresh_token");
    expect(grants).toHaveLength(2);
  });

  it("starts a new login with the larger scope, at most twice", async () => {
    const { login, answers, loginUrl } = await setup();
    const fetch = await login();
    const refused = () => {
      const header = 'Bearer error="insufficient_scope", scope="a b"';
      return new Response(null, { status: 403, headers: { "www-authenticate": header } });
    };
    answers.push(refused(), refused(), refused());
    const url = await loginUrl(fetch(server));
    expect(url.searchParams.get("scope")).toBe("a offline_access b");
    await loginUrl(fetch(server));
    await expect(fetch(server)).rejects.toMatchObject({ code: "permission_missing" });
  });

  it("keeps a token that was renewed while a call was running", async () => {
    const { auth, stored, login, answers, loginUrl, issuer } = await setup();
    const fetch = await login();
    const header = 'Bearer error="insufficient_scope", scope="a b"';
    answers.push(new Response(null, { status: 403, headers: { "www-authenticate": header } }));
    await loginUrl(fetch(server));
    let release = (): void => undefined;
    const slow = new Promise<Response>((resolve) => {
      release = () => resolve(new Response("ok"));
    });
    answers.push(slow as unknown as Response);
    const pending = fetch(server);
    await new Promise((resolve) => setTimeout(resolve, 10));
    issuer.clock.advance(3600);
    await fetch(server);
    release();
    await pending;
    const sealer = new ZitadelSealer(auth.config.secrets ?? []);
    const last = stored.mock.calls.at(-1)?.[1] as string;
    const saved = JSON.parse((await sealer.open("mcp-client", last)) as string) as object;
    const refreshed = issuer.requests.filter(
      (one) => one.body.get("grant_type") === "refresh_token",
    );
    expect(refreshed).toHaveLength(1);
    expect(saved).not.toHaveProperty("stepUps");
    const used = refreshed[0]?.body.get("refresh_token");
    expect(saved).not.toHaveProperty("refresh", used);
  });

  it("gets a new token once for invalid_token", async () => {
    const { issuer, client, answers } = await setup();
    const call = await client.connectService(server);
    const header = { "www-authenticate": 'Bearer error="invalid_token"' };
    answers.push(new Response(null, { status: 401, headers: header }));
    expect((await call(server)).status).toBe(200);
    const tokens = issuer.requests.filter((one) => one.url.pathname === "/token");
    expect(tokens).toHaveLength(2);
  });

  it("gives permission_missing, because a job cannot log in again", async () => {
    const { client, answers } = await setup();
    const call = await client.connectService(server);
    const header = { "www-authenticate": 'Bearer error="insufficient_scope"' };
    answers.push(new Response(null, { status: 403, headers: header }));
    await expect(call(server)).rejects.toMatchObject({ code: "permission_missing" });
  });

  it("drops a reserved scope of a challenge", async () => {
    const { login, answers, loginUrl } = await setup();
    const fetch = await login();
    const header = 'Bearer error="insufficient_scope", scope="a urn:zitadel:x b"';
    answers.push(new Response(null, { status: 403, headers: { "www-authenticate": header } }));
    const url = await loginUrl(fetch(server));
    expect(url.searchParams.get("scope")).toBe("a offline_access b");
  });
});

describe("ConnectRefusesPrivateAndPlainAddresses", () => {
  it.each([
    [{ allowedIssuers: [] }, {}, "issuer_not_allowed"],
    [{}, { code_challenge_methods_supported: [] }, "server_refused"],
    [{ allowedPrivateHosts: [] }, {}, "server_refused"],
  ] as const)("fails with %j and %j by %s", async (options, extra, code) => {
    const { client } = await setup(options as never, extra);
    const target = "https://127.0.0.1/mcp" as never;
    const address = "allowedPrivateHosts" in options ? target : server;
    await expect(client.connect(address, { owner: "ada" })).rejects.toMatchObject({ code });
  });

  it("refuses a name that does not resolve", async () => {
    const { client } = await setup({ allowedPrivateHosts: [] });
    await expect(
      client.connect("https://nowhere.invalid/mcp" as never, { owner: "ada" }),
    ).rejects.toMatchObject({
      code: "server_refused",
    });
  });

  it.each([
    [{ registrations: [] }, "registrations"],
    [{ redirectUrl: "http://app.example.com/cb" }, "redirectUrl"],
  ] as const)("refuses to start with %j", async (options, field) => {
    await expect(setup(options)).rejects.toThrow(`config_invalid (${field})`);
  });
});

describe("OnlyPublicAddressesAreDialed", () => {
  it.each([
    "127.0.0.1",
    "::1",
    "169.254.169.254",
    "10.0.0.1",
    "100.100.100.200",
    "0.0.0.0",
    "::ffff:127.0.0.1",
    "64:ff9b::a9fe:a9fe",
    "64:ff9b:1::a00:1",
    "2002:7f00:1::",
    "::127.0.0.1",
    "198.18.0.1",
    "198.19.255.1",
    "192.0.0.192",
    "240.0.0.1",
    "2001::1",
  ])(
    "refuses a name that answers with a private address while it connects: %s",
    async (address) => {
      const lookup = vi
        .spyOn(dns, "lookup")
        .mockImplementation(((
          _host: string,
          _options: unknown,
          callback: (error: null, found: readonly object[]) => void,
        ) =>
          callback(null, [
            { address, family: address.includes(":") ? 6 : 4 },
          ])) as typeof dns.lookup);
      const issuer = await ZitadelFakeIssuer.create();
      const auth = new ZitadelAuth(issuer.config(), { clock: issuer.clock });
      const client = new ZitadelMcpClient(auth, { store: new ZitadelMemoryTokenStore() });
      await expect(client.connect(server, { owner: "ada" }), address).rejects.toMatchObject({
        code: "server_refused",
      });
      expect(lookup).toHaveBeenCalledOnce();
      lookup.mockRestore();
    },
  );
});

describe("ConnectRefusesPrivateAndPlainAddresses", () => {
  const auth = async () => new ZitadelAuth((await ZitadelFakeIssuer.create()).config());

  it("needs secrets for a store of the application", async () => {
    const held = new ZitadelMemoryTokenStore();
    const own = {
      get: held.get.bind(held),
      put: held.put.bind(held),
      take: held.take.bind(held),
    };
    const found = await auth();
    const plain = new ZitadelAuth({ issuer: found.config.issuer, clientId: found.config.clientId });
    const redirectUrl = "https://app.example.com/auth/callback";
    expect(() => new ZitadelMcpClient(plain, { store: own, redirectUrl })).toThrow(
      "config_invalid (secrets)",
    );
    expect(() => new ZitadelMcpClient(plain, { store: held, redirectUrl })).not.toThrow();
  });

  it("refuses a redirect address with a fragment", async () => {
    const found = await auth();
    const redirectUrl = "https://app.example.com/auth/callback#part";
    expect(() => new ZitadelMcpClient(found, { redirectUrl })).toThrow(
      "config_invalid (redirectUrl)",
    );
  });
});

interface AppClientCase {
  readonly name: string;
  readonly listed: readonly string[];
  readonly server: string;
  readonly used: boolean;
}

const appClient = {
  cases: [
    {
      name: "the listed origin",
      listed: ["https://mcp.example.com"],
      server: "https://mcp.example.com/mcp",
      used: true,
    },
    {
      name: "a trailing slash",
      listed: ["https://mcp.example.com/"],
      server: "https://mcp.example.com/mcp",
      used: true,
    },
    {
      name: "the default port",
      listed: ["https://mcp.example.com:443"],
      server: "https://mcp.example.com/mcp",
      used: true,
    },
    {
      name: "another letter case",
      listed: ["https://MCP.example.com"],
      server: "https://mcp.example.com/mcp",
      used: true,
    },
    {
      name: "a local server",
      listed: ["http://localhost:3000"],
      server: "http://localhost:3000/mcp",
      used: true,
    },
    {
      name: "an empty list",
      listed: [],
      server: "https://mcp.example.com/mcp",
      used: false,
    },
    {
      name: "another host",
      listed: ["https://mcp.example.com"],
      server: "https://other.example.com/mcp",
      used: false,
    },
    {
      name: "a subdomain",
      listed: ["https://example.com"],
      server: "https://mcp.example.com/mcp",
      used: false,
    },
    {
      name: "a longer host",
      listed: ["https://mcp.example.com"],
      server: "https://mcp.example.com.other.test/mcp",
      used: false,
    },
    {
      name: "another port",
      listed: ["https://mcp.example.com"],
      server: "https://mcp.example.com:8443/mcp",
      used: false,
    },
    {
      name: "another scheme",
      listed: ["https://localhost:3000"],
      server: "http://localhost:3000/mcp",
      used: false,
    },
  ],
  refused: [
    "",
    "mcp.example.com",
    "http://mcp.example.com",
    "ftp://mcp.example.com",
    "https://mcp.example.com/mcp",
    "https://mcp.example.com?a=1",
    "https://mcp.example.com#a",
    "https://user@mcp.example.com",
    "https://*.example.com",
  ],
} as { cases: AppClientCase[]; refused: string[] };

describe("AppClientServerVectors", () => {
  const clientFor = async (listed: readonly string[], server: string) => {
    const issuer = await ZitadelFakeIssuer.create();
    const target = new URL(server);
    const fetch: typeof globalThis.fetch = async (input, init) => {
      const request = new Request(input, init);
      const url = new URL(request.url);
      if (url.pathname.startsWith("/.well-known/oauth-protected-resource")) {
        return Response.json({ resource: server, authorization_servers: [issuer.issuer] });
      }
      if (url.origin === target.origin) {
        return new Response(null, { status: 401 });
      }
      if (url.pathname === "/.well-known/oauth-authorization-server") {
        return Response.json({
          issuer: issuer.issuer,
          authorization_endpoint: `${issuer.issuer}/authorize`,
          token_endpoint: `${issuer.issuer}/token`,
          code_challenge_methods_supported: ["S256"],
        });
      }
      return issuer.fetch(request);
    };
    const auth = new ZitadelAuth(issuer.config(), {
      fetch,
      clock: issuer.clock,
      allowedPrivateHosts: [target.hostname, "issuer.example.com"],
    });
    const store = new ZitadelMemoryTokenStore({ clock: issuer.clock });
    return new ZitadelMcpClient(auth, { store, appClientServers: listed });
  };

  it.each(appClient.cases)("$name", async ({ listed, server, used }) => {
    const client = await clientFor(listed, server);
    const failure = await client
      .connect(server as ZitadelResourceUrl, { owner: "ada" })
      .catch((error: unknown) => error as ZitadelAuthError);
    expect(failure).toMatchObject({ code: used ? "login_required" : "server_refused" });
    if (used) {
      const { loginUrl } = (failure as ZitadelAuthError).details as { loginUrl: URL };
      expect(loginUrl.searchParams.get("client_id")).toBe("client-1");
    }
  });

  it.each(appClient.refused)("refuses the entry %j", async (entry) => {
    await expect(clientFor([entry], server)).rejects.toThrow("config_invalid (appClientServers)");
  });
});
