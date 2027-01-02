import { ZitadelSealer, ZitadelSecret } from "../../src/credential/credential.ts";
import {
  loginPageUrl,
  pendingSignIn,
  ZitadelAttemptCookie,
  ZitadelReturnTo,
} from "../../src/login/redirect.ts";
import { createServices } from "../../src/port/port.ts";

const callback = "https://app.example.com/auth/callback";
interface Payload {
  readonly name?: string;
  readonly sealed: string;
  readonly now: number;
}

// The reader of the attempt cookie, over http, at the time of the vector.
async function read(secret: string, { sealed, now }: Payload) {
  const sealer = new ZitadelSealer([ZitadelSecret.from(secret)]);
  const clock = { now: () => new Date(now * 1000) };
  const cookies = new ZitadelAttemptCookie(sealer, { clock }, false);
  return cookies.read(
    new Request("http://localhost/", { headers: { cookie: `zitadel-attempt=${sealed}` } }),
  );
}

describe("ParseReturnTo", () => {
  const resolve = (value: string | undefined) => ZitadelReturnTo.resolve(value, callback, "/d");

  it.each(["/orders?a=1#b", "/"])("keeps %s", (value) => {
    expect(resolve(value)).toBe(value);
  });

  it.each([
    undefined,
    "https://evil.example",
    "//evil.example",
    "/\\evil.com",
    "\\\\evil.com",
    "/%5Cevil.com",
    "/a\tb",
    "/a\nb",
    "orders",
    "http://app.example.com/a",
    "/%2F%2Fevil",
    "javascript:alert(1)",
    "/a\n",
    " /a",
    "",
    "https://u@app.example.com/a",
    "https://app.example.com//evil",
  ])("refuses %j", (value) => {
    expect(resolve(value)).toBe("/d");
  });

  it("keeps only the path of an address of its own origin", () => {
    expect(resolve("https://app.example.com/a")).toBe("/a");
  });
});

describe("AttemptCookie", () => {
  const sealer = new ZitadelSealer([ZitadelSecret.from("a".repeat(32))]);
  const attempts = new ZitadelAttemptCookie(sealer, createServices());
  const attempt = {
    state: "s",
    nonce: "n",
    verifier: "v",
    return_to: "/",
    created_at: Math.floor(Date.now() / 1000),
  };
  const requestOf = (header: string) =>
    new Request(callback, { headers: { cookie: header.split(";")[0] as string } });

  it("writes the assurance in the form that all libraries share", async () => {
    const header = await attempts.write([
      { ...attempt, assurance: { mfa: true, maxAgeSeconds: 2, acr: ["x"] } },
    ]);
    const value = header.slice(header.indexOf("=") + 1, header.indexOf(";"));
    expect(JSON.parse((await sealer.open("attempt", value)) as string)).toEqual([
      { ...attempt, assurance: { mfa: true, maxAgeSeconds: 2, acrValues: ["x"] } },
    ]);
  });

  it.each([
    [{}, undefined],
    [
      { mfa: true, maxAgeSeconds: 3, acrValues: ["x"] },
      { mfa: true, maxAgeSeconds: 3, acr: ["x"] },
    ],
  ])("reads the assurance %o", async (wire, expected) => {
    const value = await sealer.seal("attempt", JSON.stringify([{ ...attempt, assurance: wire }]));
    const [found] = await attempts.read(requestOf(`__Host-zitadel-attempt=${value}`));
    expect(found?.assurance).toEqual(expected);
  });

  it("is a protected cookie with the host prefix", async () => {
    const header = await attempts.write([attempt]);
    expect(header).toMatch(/^__Host-zitadel-attempt=/);
    expect(header).toContain("Secure");
    expect(header).toContain("HttpOnly");
  });

  it("keeps the newest five attempts", async () => {
    const many = [..."abcdefg"].map((state) => ({ ...attempt, state }));
    const found = await attempts.read(requestOf(await attempts.write(many)));
    expect(found.map((one) => one.state)).toEqual([..."cdefg"]);
  });

  it("forgets an attempt after ten minutes", async () => {
    let now = 1000;
    const clock = { now: () => new Date(now * 1000) };
    const timed = new ZitadelAttemptCookie(sealer, { clock });
    const request = requestOf(await timed.write([{ ...attempt, created_at: now }]));
    now += 11 * 60;
    expect(await timed.read(request)).toEqual([]);
  });

  it("clears the cookie for an empty list", async () => {
    expect(await attempts.write([])).toContain("Max-Age=0");
  });
});

describe("ReturnToVectors", () => {
  const file = {
    origin: "https://app.example.com/auth/callback",
    safe: [
      {
        value: "/",
        path: "/",
      },
      {
        value: "/orders",
        path: "/orders",
      },
      {
        value: "/orders?page=2#top",
        path: "/orders",
      },
      {
        value: "https://app.example.com/orders",
        path: "/orders",
      },
    ],
    refused: [
      "",
      "orders",
      "https://evil.example.com/",
      "//evil.com",
      "/\\evil.com",
      "\\\\evil.com",
      "/%5Cevil.com",
      "/\tevil.com",
      "/\n/evil.com",
      " /orders",
      "https://user@app.example.com/",
      "javascript:alert(1)",
      "http://app.example.com/orders",
      "/%2F%2Fevil.com",
    ],
  } as {
    origin: string;
    safe: { value: string; path: string }[];
    refused: string[];
  };

  it.each(file.safe)("accepts $value", ({ value, path }) => {
    const result = ZitadelReturnTo.resolve(value, file.origin, "/fallback");
    expect(new URL(result, file.origin).pathname).toBe(path);
  });

  it.each(file.refused)("refuses %j", (value) => {
    expect(ZitadelReturnTo.resolve(value, file.origin, "/fallback")).toBe("/fallback");
  });
});

describe("AttemptVectors", () => {
  it("reads the attempt of another library", async () => {
    const file = {
      cases: [
        {
          plaintext: '{"sub":"ada"}',
          purpose: "session",
          sealed: "AUxfJC7N6y0tYWgcSb3-CcspwFhbIwjiGeFetuN_5oAxc0kdjppI1R66",
        },
        {
          plaintext: "",
          purpose: "attempt",
          sealed: "AWZaYLthVHMP27S74jkmp2JMc15BfIuhVG2GCFo",
        },
      ],
      secret: "0123456789abcdef0123456789abcdef",
      names: {
        session: "__Host-zitadel-session",
        chunk: "__Host-zitadel-session.{1..9}",
        attempt: "__Host-zitadel-attempt",
        logout: "__Host-zitadel-logout",
      },
      chunkSize: 4000,
      maxChunks: 9,
      loopbackDropsPrefix: true,
      purposes: [
        "session",
        "session-id",
        "attempt",
        "logout",
        "renewal",
        "service-token",
        "mcp-question",
        "mcp-client",
        "dpop-nonce",
      ],
      payloads: [
        {
          name: "session",
          purpose: "session",
          now: 1700000000,
          sealed:
            "AYnhwmiAynDDpC3TNcsLVpq0RgtqWdrZGPNhlOTGM4OCbvrJ_I57qF6WuitYL4DEm_0jUXjWUANpkWC41R7fbQH1CwDXyxgdM77USQxfE4C08ZM1Y1SwDhGTi2NDdizXScfFNlVtUXsBVf20dlvjdMa9RrswJeRgU0hlC-iI5vatDcjGvwRrLoeUVi2DU3SrjT5Nf0px34dngMOQcNHzsyyvWc94BRBLJV5D85V4TYRH50npnQM7jbIlYyyQEihoF_AnmnjUNzzFcVMyIwy1UKMcE1HcpIUMmNo8U2AXaPLnFiswUE_BRjuYDAkJYoAcu5nykWXtDBCPR5wMK8LFC80mWVwWPkRcVdGW-PDSySguDHrYhcxUq59fsJuFMS5tsVHAyFYGykKhWt-xEKSUBlc8kd-d8cvlNj40r0UCXt1e1xfUwbGiajCrj0dslIr3FY8gok7KZx5XwfUx84pRugvUe1h6lGm_Gic8h18iEq6YZMb7euHJn3Qe0O_GljlECo6C6Xsj1LKb_3uNloGBmqx733IU9T3Mo0gLfoDWx_gSlconfseiiycOluhvTp76gLWsVn5u5Q6zNm0g50YRM-r1_xR-AmwK1u3lB1xNlIfV",
          json: {
            id: "s1",
            user_id: "ada",
            server_session_id: "z1",
            team: "acme",
            auth_time: 1700000000,
            acr: "mfa",
            amr: ["pwd", "mfa"],
            claims: {
              sub: "ada",
            },
            tokens: {
              access_token: "access-1",
              expires_at: 1700003600,
              refresh_token: "refresh-1",
              id_token: "id-1",
            },
            resources: {
              "https://api.example.com": {
                access_token: "access-1",
                expires_at: 1700003600,
                refresh_token: "refresh-1",
                id_token: "id-1",
              },
            },
            created_at: 1700000000,
            last_used: 1700000000,
          },
        },
        {
          name: "login attempts",
          purpose: "attempt",
          now: 1700000000,
          sealed:
            "ATP4Vf3MobtzuxuSgz8KgEaUItiCIr8heDT2QtC-oSMqt1P_jFy5H_CQ3MPkUqcSq3AeGwYW_ZsDIUOrcpHwq6FFw4EaiDN2Xlu6kMFKU8wdaHti32TWxKfZce96n9_tH4rUrhwSOJS0Nfkl8ABODUzfeuBbUtEcQ6I7Un9qiS0ReiAPd6Gfq_W_nJr2K_XGMwu0sxDUPI0x-6-bOTpkIuQLYTQD1I-vQyrlP0iCyrDrW_VY7oRdU2XblKhIpp40seWWUauJcC5rihyl4hPr_dlB-8DYJzhbuxGWP1MPrFr1q49JUYu_lFtMgej9mVyi0RoN6ZtEM3iojsZX",
          json: [
            {
              state: "state-1",
              nonce: "nonce-1",
              verifier: "verifier-1",
              return_to: "/home",
              scopes: ["openid", "offline_access"],
              created_at: 1700000000,
              team: "acme",
              assurance: {
                mfa: true,
                maxAgeSeconds: 300,
                acrValues: ["mfa"],
              },
            },
          ],
        },
      ],
    } as unknown as { secret: string; payloads: Payload[] };
    const payload = file.payloads.find((one) => one.name === "login attempts") as Payload;
    const list = await read(file.secret, payload);
    expect(list).toHaveLength(1);
    expect(list[0]).toMatchObject({
      state: "state-1",
      verifier: "verifier-1",
      assurance: { mfa: true, maxAgeSeconds: 300, acr: ["mfa"] },
    });
  });
});

describe("ResourceVectorAttempt", () => {
  it("reads the resources and projects of another library", async () => {
    const file = {
      audience: [
        {
          accepted: true,
          aud: ["287456"],
          dialect: "v4",
          name: "v4 with a project",
          project: "287456",
          resource: "https://payroll.example.com",
        },
        {
          accepted: false,
          aud: ["https://payroll.example.com"],
          dialect: "v4",
          name: "v4 with a project, only the resource",
          project: "287456",
          resource: "https://payroll.example.com",
        },
        {
          accepted: true,
          aud: ["https://payroll.example.com"],
          dialect: "v4",
          name: "v4 without a project",
          resource: "https://payroll.example.com",
        },
        {
          accepted: false,
          aud: ["287456"],
          dialect: "v4",
          name: "v4 without a project, another audience",
          resource: "https://payroll.example.com",
        },
        {
          accepted: false,
          aud: ["287456"],
          dialect: "v5",
          name: "v5 ignores the project",
          project: "287456",
          resource: "https://payroll.example.com",
        },
        {
          accepted: false,
          aud: ["https://payroll.example.com/"],
          dialect: "v5",
          name: "a slash is another address",
          resource: "https://payroll.example.com",
        },
      ],
      payloads: [
        {
          json: {
            id: "s1",
            user_id: "ada",
            tokens: {
              access_token: "access-1",
              expires_at: 1700003600,
              refresh_token: "refresh-1",
            },
            resources: {
              "https://api.example.com": {
                access_token: "access-2",
                expires_at: 1700003600,
              },
              "https://calendar.example.com": {},
              "https://payroll.example.com": {
                project: "287456",
              },
            },
            created_at: 1700000000,
            last_used: 1700000000,
          },
          name: "session",
          now: 1700000000,
          purpose: "session",
          sealed:
            "AYdqNb0uu-dJ2dZBHCujumz9OpuAEZ_esZ3J1zmtuGQC4V3Gq_YIigdZgX9WB4jDbx7ekmItdZh7fUWjeeKZIMykfoKglDzNynIFk6pntMR82qQbzyCNulDtuqRZVVqF-JsKhJujZbnxZlmmEvpCwDIqVWV1l-3pRTYw754etN6pZ831TB2Z_wUiFw9svsetOt-HwqMOSxufQqzWLURMo6QtLEkYGVu7iN4xqlhqLY-IPoT-Tx8znBzUvduotZLKAH42Ih488zmv4Bi8UdVc-Zab-tOz900L7a1hxZcIgjJm1sDiVEMiKeOSg3rR4QL06TJvXzHVGaKYVDlJQK2Q-7oBst5sfhiGvdAxMCXeBCZbLjvlQynzioHwvE-D9F3fCNFqs1ATWKWBKN0BBgHmpUR4ezfVYjAYWUMmYgBvRVq_Zd7BBcftTRci7dZqc0Z_fNUWYA8rOqExFSgPNN5FiFHN-R4GF3XEHTMogIjDcwOZ",
        },
        {
          json: [
            {
              state: "state-1",
              nonce: "nonce-1",
              verifier: "verifier-1",
              return_to: "/home",
              created_at: 1700000000,
              resources: ["https://calendar.example.com", "https://payroll.example.com"],
              projects: {
                "https://payroll.example.com": "287456",
              },
            },
          ],
          name: "login attempts",
          now: 1700000000,
          purpose: "attempt",
          sealed:
            "AXLntN22yAsJZFqsj0AII_9vcfrxC6Xg0Ft1XGorCjxKz-zJKfpiqobwWJTOyPsowtLEYNU48lebUxwIOw6i4n8WbiHbEDfWO49acFeCisOMMXvulgPQbtrKe61KrCqUdcDGDHZd-0u2qHSSk015n25wul4jYrkodXEQ4rlHXcLG7hbt8X0CNJAdaIBRWAUn_8UHamKFvcyOiM0rpEQI4uS6tYwMJKBnCAcjXSyf4RWptSgrDQ-YiYsbQRh-qn_MGyz7eDWth1o0j9i6d0_rBCCxGy27_a07K5Hb1WyHxtlwJIF7IKp-0xwmFS1gOZj_rBTIjOamiokgqnsIRYfrhs2nkAqK39o",
        },
      ],
      secret: "0123456789abcdef0123456789abcdef",
    } as unknown as { secret: string; payloads: Payload[] };
    const list = await read(file.secret, file.payloads[1] as Payload);
    expect(list).toHaveLength(1);
    expect(list[0]?.resources).toHaveLength(2);
    expect(list[0]?.projects?.["https://payroll.example.com"]).toBe("287456");
  });
});

const hosted = {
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
  readonly loginRedirects: readonly {
    readonly name: string;
    readonly loginPath: string;
    readonly request: string;
    readonly options: Record<string, string>;
    readonly path: string;
    readonly query: Record<string, string>;
  }[];
  readonly pendingSignIn: { readonly pending: string[]; readonly none: string[] };
};

describe("LoginPageVectors", () => {
  it.each(hosted.loginRedirects)("$name", (one) => {
    const request = new URL(one.request, "https://app.example.com");
    const page = loginPageUrl(one.loginPath, request, one.options);
    expect(page.startsWith("/")).toBe(true);
    const parsed = new URL(page, "https://app.example.com");
    expect(parsed.pathname).toBe(one.path);
    expect(Object.fromEntries(parsed.searchParams)).toEqual(one.query);
  });

  it("never names another host in next", () => {
    const page = loginPageUrl("/login", new URL("https://app.example.com//evil.example"));
    expect(page).toBe("/login?next=%2Fevil.example");
  });
});

describe("PendingSignInVectors", () => {
  it.each(hosted.pendingSignIn.pending)("has work for %j", (query) => {
    expect(pendingSignIn(new URLSearchParams(query))).toBe(true);
  });

  it.each(hosted.pendingSignIn.none)("has none for %j", (query) => {
    expect(pendingSignIn(new URLSearchParams(query))).toBe(false);
  });
});
