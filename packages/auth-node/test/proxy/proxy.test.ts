import { ZitadelSecret } from "../../src/credential/credential.ts";
import { ZitadelProjectId } from "../../src/identifier/identifier.ts";
import { ZitadelHostedProxy, ZitadelProxyHeaders } from "../../src/proxy/proxy.ts";
import { ZitadelHostedSession } from "../../src/session/sources.ts";

const vectors = {
  description:
    "Hosted mode. The project is abc and the login page is /login unless a case says otherwise. Compare the query of a redirect as parameters, not as text.",
  loginPaths: {
    valid: ["/login", "/auth/sign-in", "/login/", "/login?lang=de", "/a.b/login"],
    invalid: [
      "",
      "login",
      "//evil.example",
      "https://evil.example/login",
      "/\\evil.example",
      "/a//b",
      "/../admin",
      "/a/%2e%2e/b",
      "/./login",
      "/\tlogin",
      "/log\nin",
    ],
  },
  signInOptions: {
    valid: [
      {},
      {
        accountName: "ada@example.com",
        flowPurpose: "reauth",
        teamId: "acme",
      },
      {
        flowPurpose: "link_account",
      },
    ],
    invalid: [
      {
        flowPurpose: "other",
      },
      {
        accountName:
          "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
      },
      {
        accountName: "a\u0000b",
      },
      {
        accountName: "a‮b",
      },
      {
        teamId:
          "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
      },
      {
        teamId: "a\nb",
      },
    ],
  },
  loginRedirects: [
    {
      name: "next holds the path and the query",
      loginPath: "/login",
      request: "/reports?tab=open",
      options: {},
      path: "/login",
      query: {
        next: "/reports?tab=open",
      },
    },
    {
      name: "sign-in options go beside next",
      loginPath: "/login",
      request: "/a",
      options: {
        accountName: "ada@example.com",
        flowPurpose: "reauth",
        teamId: "acme",
      },
      path: "/login",
      query: {
        next: "/a",
        account_name: "ada@example.com",
        flow_purpose: "reauth",
        team_id: "acme",
      },
    },
    {
      name: "an earlier next is not nested",
      loginPath: "/login",
      request: "/a?next=%2Fb&x=1",
      options: {},
      path: "/login",
      query: {
        next: "/a?x=1",
      },
    },
    {
      name: "the login path keeps its query but not its next",
      loginPath: "/login?lang=de&next=%2Fz",
      request: "/a",
      options: {},
      path: "/login",
      query: {
        lang: "de",
        next: "/a",
      },
    },
  ],
  pendingSignIn: {
    pending: [
      "auth_request=1",
      "flow=abc",
      "flow=",
      "flow_purpose=profiling",
      "flow_purpose=reauth",
      "flow_purpose=link_account",
    ],
    none: ["", "flow_purpose=login", "flow_purpose=register", "flow_purpose=recovery", "next=%2Fa"],
  },
  probe: [
    {
      name: "live",
      status: 200,
      body: {
        session_id: "s",
        project_id: "abc",
        user_id: "ada",
        user: {
          identifier: "ada@example.com",
          identifier_property: "email",
          display: "Ada",
        },
      },
      verdict: "live",
    },
    {
      name: "unauthorized",
      status: 401,
      body: {
        code: "auth.unauthorized",
      },
      verdict: "refused",
    },
    {
      name: "session not found",
      status: 404,
      body: {
        code: "sess.not_found",
      },
      verdict: "refused",
    },
    {
      name: "route not found",
      status: 404,
      body: {
        code: "req.not_found",
      },
      verdict: "undecided",
    },
    {
      name: "bare not found",
      status: 404,
      body: {},
      verdict: "undecided",
    },
    {
      name: "another project",
      status: 403,
      body: {
        code: "sess.project_mismatch",
      },
      verdict: "anonymous",
    },
    {
      name: "forbidden",
      status: 403,
      body: {
        code: "auth.forbidden",
      },
      verdict: "undecided",
    },
    {
      name: "answer of another project",
      status: 200,
      body: {
        session_id: "s",
        project_id: "abcd",
        user_id: "ada",
      },
      verdict: "anonymous",
    },
    {
      name: "no user",
      status: 200,
      body: {
        session_id: "s",
        project_id: "abc",
      },
      verdict: "anonymous",
    },
    {
      name: "not JSON",
      status: 200,
      body: "<html>",
      verdict: "undecided",
    },
    {
      name: "server error",
      status: 500,
      body: {},
      verdict: "undecided",
    },
    {
      name: "rate limit",
      status: 429,
      body: {},
      verdict: "undecided",
    },
  ],
  cookieNames: [
    {
      project: "abc",
      secure: true,
      name: "__Host-zitadel_session_abc",
      shared: "__Host-zitadel_session",
    },
    {
      project: "abc",
      secure: false,
      name: "zitadel_session_abc",
      shared: "zitadel_session",
    },
    {
      project: "a b;c",
      secure: true,
      name: "__Host-zitadel_session_a%20b%3Bc",
      shared: "__Host-zitadel_session",
    },
  ],
  proxyPaths: {
    forwarded: [
      "/__nextgen/api/v1/projects/abc/sessions/me",
      "/__nextgen/idp/google/callback",
      "/__nextgen/oauth/abc",
      "/__nextgen/oauth/abc/token",
      "/__nextgen/oauth/abc/.well-known/openid-configuration",
      "/__nextgen/.well-known/oauth-authorization-server/oauth/abc",
      "/__nextgen/.well-known/openid-configuration/oauth/abc",
      "/.well-known/oauth-authorization-server/__nextgen/oauth/abc",
    ],
    refused: [
      "/__nextgen/oauth",
      "/__nextgen/oauth/abcd",
      "/__nextgen/oauth/abcd/token",
      "/__nextgen/oauth/ab",
      "/__nextgen/.well-known/oauth-authorization-server/oauth/abcd",
      "/__nextgen/.well-known/openid-configuration/oauth/abcd",
      "/__nextgen/.well-known/oauth-authorization-server/oauth",
      "/.well-known/oauth-authorization-server/__nextgen/oauth/abcd",
      "/.well-known/oauth-authorization-server/__nextgen/oauth/abc/x",
      "/.well-known/oauth-authorization-server/__nextgen/oauth",
      "/__nextgen/%6Fauth/abc/token",
      "/__nextgen/oauth/abc/../abcd/token",
      "/__nextgen/oauth/abc%2F..%2Fabcd",
      "/__nextgen/admin",
    ],
  },
  forwardedFor: [
    {
      name: "not trusted",
      trust: false,
      peer: "192.0.2.1",
      sent: "203.0.113.9",
      forwarded: "192.0.2.1",
    },
    {
      name: "trusted",
      trust: true,
      peer: "192.0.2.1",
      sent: "203.0.113.9",
      forwarded: "203.0.113.9, 192.0.2.1",
    },
    {
      name: "trusted without a chain",
      trust: true,
      peer: "192.0.2.1",
      sent: "",
      forwarded: "192.0.2.1",
    },
  ],
  meReads: {
    profile: "/api/v1/projects/abc/users/me",
    userSchema: "/api/v1/projects/abc/users/me/schema",
    sessionDetails: "/api/v1/projects/abc/sessions/me",
    sessions: "/api/v1/projects/abc/users/me/sessions",
    passkeys: "/api/v1/projects/abc/users/me/passkeys",
    identityLinks: "/api/v1/projects/abc/users/me/identity_links",
    consents: "/api/v1/projects/abc/users/me/consents",
    passwordState: "/api/v1/projects/abc/users/me/password",
    accessTokens: "/api/v1/platform/users/me/personal_access_tokens",
    teams: "/api/v1/projects/abc/users/me/teams",
  },
} as {
  readonly proxyPaths: { readonly forwarded: string[]; readonly refused: string[] };
  readonly forwardedFor: readonly {
    readonly name: string;
    readonly trust: boolean;
    readonly peer: string;
    readonly sent: string;
    readonly forwarded: string;
  }[];
};

const exchange = "/__nextgen/api/v1/projects/abc/sessions/exchange";
const probe = "/__nextgen/api/v1/projects/abc/sessions/me";
const own = "__Host-zitadel_session_abc";
const shared = "__Host-zitadel_session";
const answer = {
  session_id: "s",
  project_id: "abc",
  user_id: "ada",
  expires_at: "2100-01-01T00:00:00Z",
};

interface Setup {
  // `null` reads the address of the application from each request.
  readonly app?: string | null;
  readonly loginPath?: string;
  readonly trust?: boolean;
  readonly timeoutMs?: number;
  readonly peer?: string;
  readonly project?: string;
  readonly reply?: (request: Request, signal: AbortSignal) => Response | Promise<Response>;
}

// A ZITADEL behind a proxy.
function world(setup: Setup = {}) {
  const got: Request[] = [];
  const hosted = new ZitadelHostedSession({
    projectId: ZitadelProjectId.from(setup.project ?? "abc"),
    projectSecret: ZitadelSecret.from("project-secret"),
    fetch: async (input, init) => {
      const request = new Request(input, init);
      got.push(request);
      return setup.reply?.(request, init?.signal as AbortSignal) ?? new Response("ok");
    },
  }).forServer("https://zitadel.example.com", false, {
    perRequestOrigin: setup.app === null,
    trustForwardedHeaders: setup.trust,
    timeoutMs: setup.timeoutMs,
  });
  const proxy = new ZitadelHostedProxy({
    hosted,
    server: "https://zitadel.example.com",
    app: setup.app === null ? undefined : (setup.app ?? "https://app.example.com/auth/callback"),
    loginPath: setup.loginPath,
    clientAddress: () => setup.peer,
  });
  const call = (
    method: string,
    path: string,
    headers: Record<string, string> = {},
    body?: string,
  ) => {
    got.length = 0;
    const sent = body ?? (method === "GET" ? undefined : "{}");
    return proxy.fetch(
      new Request(`http://app.internal${path}`, { method, headers, body: sent ?? null }),
    );
  };
  return { call, got, proxy };
}

const sent = (got: readonly Request[], name: string) => got[0]?.headers.get(name) ?? null;

describe("ProxyPathVectors", () => {
  it.each(vectors.proxyPaths.forwarded)("passes %s on", async (path) => {
    const { call, got } = world();
    expect((await call("GET", path)).status).toBe(200);
    expect(got).toHaveLength(1);
  });

  it.each(vectors.proxyPaths.refused)("answers %s with 404 and calls nothing", async (path) => {
    const { call, got } = world();
    expect((await call("GET", path)).status).toBe(404);
    expect(got).toHaveLength(0);
  });

  it.each(["/other", "/__nextgen", "/__nextgen/api%2fv1/x", "/__nextgen/api/v1/%zz"])(
    "answers %s with 404",
    async (path) => {
      expect((await world().call("GET", path)).status).toBe(404);
    },
  );
});

describe("AnotherIssuerIsRefusedLikeTheServerRefusesIt", () => {
  it("answers as ZITADEL does", async () => {
    const response = await world().call("GET", "/__nextgen/oauth/abcd/token");
    expect(response.headers.get("cache-control")).toBe("no-store");
    await expect(response.json()).resolves.toEqual({
      error: "invalid_request",
      error_description: "no authorization server at this issuer",
    });
  });
});

describe("TheMetadataOutsideTheReservedPathIsAsked", () => {
  it("asks for the metadata of the project", async () => {
    const { call, got } = world();
    await call("GET", "/.well-known/oauth-authorization-server/__nextgen/oauth/abc");
    expect(new URL(got[0]?.url as string).pathname).toBe(
      "/.well-known/oauth-authorization-server/oauth/abc",
    );
  });
});

describe("TheServerIsToldHowItWasReached", () => {
  it("replaces what the caller says", async () => {
    const { call, got } = world({ loginPath: "/sign-in?lang=de" });
    await call("GET", probe, {
      "x-zitadel-login-path": "/evil",
      "x-zitadel-user": "admin",
      "x-forwarded-host": "evil.example",
      "x-zitadel-csrf": "c",
    });
    expect(["login-path", "user", "csrf"].map((name) => sent(got, `x-zitadel-${name}`))).toEqual([
      "/sign-in",
      null,
      "c",
    ]);
    expect(["prefix", "host", "proto"].map((name) => sent(got, `x-forwarded-${name}`))).toEqual([
      "/__nextgen",
      "app.example.com",
      "https",
    ]);
  });
});

describe("TheLoginPathIsSlashLoginByDefault", () => {
  it("tells ZITADEL /login", async () => {
    const { call, got } = world();
    await call("GET", probe);
    expect(sent(got, "x-zitadel-login-path")).toBe("/login");
  });
});

describe("WithoutAFixedAddressTheRequestNamesIt", () => {
  it.each([
    ["not trusted", false, "app.internal", "http"],
    ["trusted", true, "app.example.com", "https"],
  ])("reads headers that are %s", async (_name, trust, host, proto) => {
    const { call, got } = world({ app: null, trust });
    await call("GET", probe, {
      "x-forwarded-host": "app.example.com",
      "x-forwarded-proto": "https",
    });
    expect([sent(got, "x-forwarded-host"), sent(got, "x-forwarded-proto")]).toEqual([host, proto]);
  });
});

describe("ForwardedForVectors", () => {
  it.each(vectors.forwardedFor)("sends the chain: $name", async (one) => {
    const { call, got } = world({ trust: one.trust, peer: one.peer });
    await call("GET", probe, one.sent ? { "x-forwarded-for": one.sent } : {});
    expect(sent(got, "x-forwarded-for")).toBe(one.forwarded);
  });
});

describe("TheExchangeGetsTheSecretOfTheProject", () => {
  it.each<[string, Record<string, string>]>([
    ["same origin fetch", { "sec-fetch-site": "same-origin" }],
    ["same origin", { origin: "https://app.example.com" }],
    ["no browser", {}],
  ])("adds it for %s", async (_name, headers) => {
    const { call, got } = world();
    await call("POST", exchange, headers);
    expect(sent(got, "authorization")).toBe("Bearer project-secret");
  });

  it("adds it for a project ID that a path escapes", async () => {
    const { call, got } = world({ project: "a b" });
    await call("POST", "/__nextgen/api/v1/projects/a%20b/sessions/exchange");
    expect(sent(got, "authorization")).toBe("Bearer project-secret");
  });
});

describe("OtherCallsDoNotGetTheSecret", () => {
  it.each<[string, string, string, Record<string, string>]>([
    ["cross site", "POST", exchange, { "sec-fetch-site": "cross-site" }],
    ["another origin", "POST", exchange, { origin: "https://evil.example" }],
    ["not a post", "GET", exchange, {}],
    ["another path", "POST", probe, {}],
    [
      "another project",
      "POST",
      "/__nextgen/api/v1/projects/abcd/sessions/exchange",
      { "sec-fetch-site": "same-origin" },
    ],
  ])("gives none for %s", async (_name, method, path, headers) => {
    const { call, got } = world();
    await call(method, path, headers);
    expect(got).toHaveLength(1);
    expect(sent(got, "authorization")).toBeNull();
  });
});

describe("TheAuthorizationOfTheCallerPasses", () => {
  it.each([exchange, "/__nextgen/oauth/abc/token"])("keeps it on %s", async (path) => {
    const { call, got } = world();
    await call("POST", path, { authorization: "Bearer mine", "proxy-authorization": "Basic eA==" });
    expect([sent(got, "authorization"), sent(got, "proxy-authorization")]).toEqual([
      "Bearer mine",
      null,
    ]);
  });
});

describe("OnlyTheOwnSessionCookieGoesUp", () => {
  it("passes no cookie or header that must not reach ZITADEL", async () => {
    const { call, got } = world();
    await call("POST", exchange, {
      connection: "x-foo",
      "x-foo": "hop",
      cookie: `${own}=tok; ${shared}=planted; __Host-zitadel-session=lib; zitadel_session_x=1; app=1; __Host-_zsso=s`,
    });
    expect(sent(got, "x-foo")).toBeNull();
    expect(sent(got, "cookie")).toBe(`__Host-_zsso=s; ${shared}=tok`);
  });
});

describe("TheSharedCookieGoesUpWithTheSessionProbeOnly", () => {
  it.each([
    [probe, `${shared}=console`],
    ["/__nextgen/api/v1/projects/abc/users/me", null],
  ])("handles %s", async (path, want) => {
    const { call, got } = world();
    await call("GET", path, { cookie: `${shared}=console` });
    expect(sent(got, "cookie")).toBe(want);
  });
});

describe("TheCookieOfTheServerBecomesTheOneOfTheApplication", () => {
  it("renames it and keeps it out of caches", async () => {
    const headers = new Headers();
    headers.append("set-cookie", `${shared}=new; Path=/x; Domain=id.example.com; Max-Age=60`);
    headers.append("set-cookie", "zitadel_session_other=x");
    const { call } = world({ reply: () => new Response(null, { headers }) });
    const response = await call("POST", exchange);
    expect(response.headers.getSetCookie()).toEqual([
      `${own}=new; Path=/; Max-Age=60; HttpOnly; SameSite=Lax; Secure`,
    ]);
    expect(response.headers.get("cache-control")).toBe("private, no-store");
  });
});

describe("AnAnswerWithoutACookieKeepsItsCacheControl", () => {
  it("leaves the answer cacheable", async () => {
    const cache = { "cache-control": "public, max-age=60" };
    const { call } = world({ reply: () => new Response("x", { headers: cache }) });
    const response = await call("GET", "/__nextgen/api/v1/x");
    expect(response.headers.get("cache-control")).toBe("public, max-age=60");
  });
});

describe("AProbedSharedSessionIsCopied", () => {
  it("copies the session and passes the answer on", async () => {
    const { call } = world({ reply: () => Response.json(answer) });
    const response = await call("GET", probe, { cookie: `${shared}=tok` });
    expect(response.headers.getSetCookie()[0]).toMatch(new RegExp(`^${own}=tok; .*Max-Age=[1-9]`));
    expect(response.headers.get("cache-control")).toBe("private, no-store");
    await expect(response.json()).resolves.toEqual(answer);
  });
});

describe("AProbeAnswerThatIsTooLargeIsNotKept", () => {
  it("answers 502 and copies nothing", async () => {
    const { call } = world({ reply: () => new Response("x".repeat((1 << 20) + 1)) });
    const response = await call("GET", probe, { cookie: `${shared}=tok` });
    expect([response.status, response.headers.getSetCookie()]).toEqual([502, []]);
  });
});

describe("SigningInOrOutRetiresTheSharedSession", () => {
  it.each([
    ["sign in", "POST", exchange, "abc", true, false],
    ["sign out", "DELETE", probe, "abc", true, true],
    ["sign out of another project", "DELETE", probe, "abcd", false, false],
  ] as const)("handles %s", async (_name, method, path, project, cleared, revoked) => {
    const { call, got } = world({
      reply: (request) => {
        if (request.method === "POST") {
          return new Response(null, { headers: { "set-cookie": `${shared}=new` } });
        }
        if (request.method === "DELETE") {
          return new Response(null, { status: 204 });
        }
        return request.url.endsWith("/csrf")
          ? Response.json({ csrf_token: "c" })
          : Response.json({ project_id: project, user_id: "ada" });
      },
    });
    const response = await call(method, path, { cookie: `${shared}=old` });
    const gone = response.headers
      .getSetCookie()
      .some((one) => one.startsWith(`${shared}=; Path=/; Max-Age=0`));
    expect(gone).toBe(cleared);
    expect(got.slice(1).some((one) => one.method === "DELETE")).toBe(revoked);
  });
});

describe("ARedirectStaysOnTheApplication", () => {
  it.each([
    ["https://evil.example.com//x?a=1", "/x?a=1"],
    ["next?flow=1", "/__nextgen/idp/google/next?flow=1"],
    ["javascript:alert(1)", null],
    ["", null],
  ])("moves the redirect %j", async (location, want) => {
    const { call } = world({ reply: () => new Response("ok", { headers: { location } }) });
    const response = await call("GET", "/__nextgen/idp/google/callback");
    expect(response.headers.get("location")).toBe(want);
  });

  it("moves a redirect of the headers alone", () => {
    const headers = new ZitadelProxyHeaders({ appCookie: own, app: new URL("https://a.example") });
    const moved = headers.response(
      new Headers({ location: "https://evil.example/ui/login?a=1" }),
      new URL("https://a.example/__nextgen/api/v1/x"),
    );
    expect(moved.get("location")).toBe("/ui/login?a=1");
  });
});

describe("ASlowServerIsCutOff", () => {
  it("answers 502 after the time limit", async () => {
    const { call } = world({
      timeoutMs: 10,
      reply: (_request, signal) =>
        new Promise((_done, fail) => signal.addEventListener("abort", () => fail(signal.reason))),
    });
    expect((await call("GET", probe)).status).toBe(502);
  });

  it("answers 408 when the body is not sent in time", async () => {
    const { proxy, got } = world({ timeoutMs: 10 });
    const request = new Request("http://app.internal/__nextgen/api/v1/x", {
      method: "POST",
      body: new ReadableStream(),
      duplex: "half",
    } as RequestInit);
    expect((await proxy.fetch(request)).status).toBe(408);
    expect(got).toHaveLength(0);
  });

  it("answers 502 when ZITADEL cannot be reached, and 413 for a large body", async () => {
    const { call } = world({ reply: () => Promise.reject(new Error("down")) });
    expect((await call("GET", "/__nextgen/api/v1/x")).status).toBe(502);
    const body = "x".repeat((1 << 20) + 1);
    expect((await call("POST", "/__nextgen/api/v1/x", {}, body)).status).toBe(413);
  });
});
