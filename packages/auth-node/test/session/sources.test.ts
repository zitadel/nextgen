import { ZitadelSealer, ZitadelSecret } from "../../src/credential/credential.ts";
import {
  decodeSession,
  encodeSession,
  ZitadelSessions,
  type ZitadelUserSession,
} from "../../src/session/session.ts";
import {
  withCookies,
  ZitadelCookieSession,
  ZitadelHostedSession,
  ZitadelMemoryStore,
  ZitadelStoredSession,
} from "../../src/session/sources.ts";
import { fakeUser, ZitadelFixedClock } from "../../src/testkit/fakes.ts";
import {
  ZitadelProjectId,
  ZitadelSessionId,
  ZitadelUserId,
} from "../../src/identifier/identifier.ts";

const sealer = new ZitadelSealer([ZitadelSecret.from("a".repeat(32))]);

const lifetime = { idleSeconds: 600, maxSeconds: 3600 };

function request(cookies: readonly string[]): Request {
  const sent = cookies.filter((one) => !one.includes("Max-Age=0")).map((one) => one.split(";")[0]);
  return new Request("https://app.example/", { headers: { cookie: sent.join("; ") } });
}

function user(
  clock: ZitadelFixedClock,
  extra: Partial<Parameters<typeof fakeUser>[0]> = {},
): ZitadelUserSession {
  return fakeUser({ clock, createdAt: clock.now(), lastUsed: clock.now(), ...extra });
}

function cookieSource(secure = true) {
  const clock = new ZitadelFixedClock();
  return { clock, source: new ZitadelCookieSession({ sealer, lifetime, clock, secure }) };
}

function storedSource() {
  const clock = new ZitadelFixedClock();
  const store = new ZitadelMemoryStore();
  return { clock, store, source: new ZitadelStoredSession({ store, sealer, lifetime, clock }) };
}

interface CookieVectors {
  readonly secret: string;
  readonly chunkSize: number;
  readonly maxChunks: number;
  readonly payloads: readonly {
    readonly name: string;
    readonly purpose: string;
    readonly sealed: string;
    readonly now: number;
    readonly json: unknown;
  }[];
}

const cookieVectors = {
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
} as CookieVectors;

describe("CookieChunksAndLimit", () => {
  it("splits a large session and clears unused chunks", async () => {
    const { clock, source } = cookieSource();
    const large = await source.save(user(clock, { claims: { big: "x".repeat(6000) } }));
    expect(large.filter((one) => /session\.\d=[^;]/.test(one))).toHaveLength(3);
    const loaded = (await source.load(request(large))) as ZitadelUserSession;
    expect(loaded.claims.big).toHaveLength(6000);
    const small = await source.save(loaded.with({ claims: {} }));
    expect(small.filter((one) => one.includes("Max-Age=0"))).toHaveLength(3);
  });

  it("clears the parts of an earlier login", async () => {
    const { clock, source } = cookieSource();
    const login = await source.save(user(clock, { claims: {} }));
    expect(login.filter((one) => /session\.\d=;/.test(one))).toHaveLength(9);
    const loaded = (await source.load(request(login))) as ZitadelUserSession;
    await expect(source.end(loaded)).resolves.toHaveLength(10);
  });

  it("refuses a session that is too large", async () => {
    const { clock, source } = cookieSource();
    const huge = user(clock, { claims: { big: "x".repeat(40_000) } });
    await expect(source.save(huge)).rejects.toMatchObject({ code: "session_too_large" });
  });
});

describe("CookieEnds", () => {
  it.each([600, 3600])("ends after %s seconds without use", async (seconds) => {
    const { clock, source } = cookieSource();
    const cookies = await source.save(user(clock));
    clock.advance(seconds);
    await expect(source.load(request(cookies))).resolves.toBeUndefined();
  });

  it("treats a changed cookie as no session", async () => {
    const { source } = cookieSource();
    await expect(source.load(request(["__Host-zitadel-session=abc"]))).resolves.toBeUndefined();
  });

  it("clears the cookie of an expired session", async () => {
    const { clock, source } = cookieSource();
    const cookies = await source.save(user(clock));
    clock.advance(600);
    const cleared = await source.expired(request(cookies));
    expect(cleared).toHaveLength(10);
    expect(cleared[0]).toBe(
      "__Host-zitadel-session=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure",
    );
    expect(cleared[9]).toBe(
      "__Host-zitadel-session.9=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure",
    );
  });

  it("clears nothing for a cookie that is not a session", async () => {
    const { source } = cookieSource();
    await expect(source.expired(request(["app=1"]))).resolves.toEqual([]);
  });
});

describe("CookieRoundTrip", () => {
  it("keeps the session in one protected cookie", async () => {
    const { clock, source } = cookieSource();
    const cookies = await source.save(user(clock));
    expect(cookies[0]).toMatch(
      /^__Host-zitadel-session=.*; Path=\/; Max-Age=3600; HttpOnly; SameSite=Lax; Secure$/,
    );
    await expect(source.load(request(cookies))).resolves.toMatchObject({ userId: "user-1" });
  });

  it("has no prefix over http", async () => {
    const { clock, source } = cookieSource(false);
    const [cookie] = await source.save(user(clock));
    expect(cookie).toMatch(/^zitadel-session=/);
    expect(cookie).not.toContain("Secure");
  });

  it("adds each cookie", () => {
    const response = withCookies(new Response(null, { status: 204 }), ["a=1", "b=2"]);
    expect(response.headers.getSetCookie()).toEqual(["a=1", "b=2"]);
  });

  it("round trips the sealed form and hides the tokens when printed", () => {
    const session = user(new ZitadelFixedClock(), { team: "t" as never, amr: ["mfa"] });
    expect(encodeSession(decodeSession(encodeSession(session)) as ZitadelUserSession)).toBe(
      encodeSession(session),
    );
    expect(JSON.stringify(session)).not.toContain("fake-access-token");
    expect(decodeSession("junk")).toBeUndefined();
  });
});

describe("CookieVectorPayloadsAndChunks", () => {
  it("holds the shared clear form and chunks", async () => {
    const vectorSealer = new ZitadelSealer([ZitadelSecret.from(cookieVectors.secret)]);
    for (const one of cookieVectors.payloads) {
      const plain = await vectorSealer.open(one.purpose, one.sealed);
      expect(JSON.parse(plain as string), one.purpose).toEqual(one.json);
    }
    const clock = new ZitadelFixedClock();
    const source = new ZitadelCookieSession({ sealer, lifetime, clock });
    const large = user(clock, { claims: { large: "x".repeat(2 * cookieVectors.chunkSize) } });
    const cookies = await source.save(large);
    expect(cookies.length).toBeGreaterThanOrEqual(3);
    expect(cookies[0]?.startsWith("__Host-zitadel-session.1=")).toBe(true);
    expect(cookies[0]?.split(";")[0]?.split("=")[1]).toHaveLength(cookieVectors.chunkSize);
    const huge = user(clock, {
      claims: { large: "x".repeat(cookieVectors.chunkSize * cookieVectors.maxChunks) },
    });
    await expect(source.save(huge)).rejects.toMatchObject({ code: "session_too_large" });
  });
});

describe("CookieVectors", () => {
  it("opens the shared session cookie", async () => {
    const payload = cookieVectors.payloads.find((one) => one.name === "session");
    const source = new ZitadelCookieSession({
      sealer: new ZitadelSealer([ZitadelSecret.from(cookieVectors.secret)]),
      lifetime,
      clock: { now: () => new Date((payload?.now as number) * 1000) },
    });
    const session = await source.load(request([`__Host-zitadel-session=${payload?.sealed}`]));
    expect(session?.userId).toBe("ada");
    expect(session?.team).toBe("acme");
    expect(session?.accessToken().reveal()).toBe("access-1");
    expect(
      session?.resourceTokens.get("https://api.example.com" as never)?.refreshToken?.reveal(),
    ).toBe("refresh-1");
  });
});

describe("ResourceVectorSession", () => {
  it("keeps each entry of another library", async () => {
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
    } as unknown as {
      readonly secret: string;
      readonly payloads: readonly {
        readonly purpose: string;
        readonly sealed: string;
        readonly json: { readonly resources: unknown };
      }[];
    };
    const one = file.payloads.find((payload) => payload.purpose === "session");
    const sealer = new ZitadelSealer([ZitadelSecret.from(file.secret)]);
    const plain = (await sealer.open("session", one?.sealed as string)) as string;
    const session = decodeSession(plain) as never;
    expect(JSON.parse(encodeSession(session)).resources).toEqual(one?.json.resources);
  });
});

describe("StoredSession", () => {
  it("keeps only the ID in the cookie and never revives a deleted session", async () => {
    const { clock, store, source } = storedSource();
    const session = user(clock);
    const cookies = await source.save(session);
    expect(cookies[0]?.length).toBeLessThan(200);
    await expect(source.load(request(cookies))).resolves.toMatchObject({ userId: "user-1" });
    await store.deleteByUser(session.userId);
    await expect(source.load(request(cookies))).resolves.toBeUndefined();
    await expect(source.save(session)).rejects.toMatchObject({ code: "login_required" });
  });

  it("clears the cookie of an expired session", async () => {
    const { clock, source } = storedSource();
    const cookies = await source.save(user(clock));
    clock.advance(600);
    await expect(source.expired(request(cookies))).resolves.toEqual([
      "__Host-zitadel-session=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure",
    ]);
  });

  it("deletes the record at the end", async () => {
    const { clock, store, source } = storedSource();
    const session = user(clock);
    await source.save(session);
    await source.end(session);
    await expect(store.read(session.id)).resolves.toBeUndefined();
  });

  it("maps a failing store", async () => {
    const { clock, store, source } = storedSource();
    vi.spyOn(store, "create").mockRejectedValue(new Error("down"));
    await expect(source.save(user(clock))).rejects.toMatchObject({ code: "store_unavailable" });
  });

  it("offers the index of its store", () => {
    expect(storedSource().source.index).toBeDefined();
  });
});

const hostedVectors = {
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
  readonly probe: readonly {
    readonly name: string;
    readonly status: number;
    readonly body: unknown;
    readonly verdict: string;
  }[];
  readonly cookieNames: readonly {
    readonly project: string;
    readonly secure: boolean;
    readonly name: string;
    readonly shared: string;
  }[];
};

const own = "__Host-zitadel_session_abc";
const shared = "__Host-zitadel_session";
const live = {
  session_id: "s",
  project_id: "abc",
  user_id: "ada",
  expires_at: "2100-01-01T00:00:00Z",
  user: { identifier: "ada@example.com", identifier_property: "email", display: "Ada" },
};

// A hosted session whose server answers each probe with the status and body.
function hosted(status = 200, body: unknown = live) {
  const calls: string[] = [];
  const source = new ZitadelHostedSession({
    projectId: ZitadelProjectId.from("abc"),
    projectSecret: ZitadelSecret.from("x"),
    fetch: async (input, init) => {
      const sent = new Request(input, init);
      calls.push(`${sent.method} ${new URL(sent.url).pathname}`);
      if (sent.url.endsWith("/csrf")) {
        return Response.json({ csrf_token: "c" });
      }
      if (sent.method === "DELETE") {
        return new Response(null, {
          status: sent.headers.get("x-zitadel-csrf") === "c" ? 204 : 403,
        });
      }
      return new Response(typeof body === "string" ? body : JSON.stringify(body), { status });
    },
  }).forServer("https://zitadel.example.com", false);
  return { source, calls };
}

const sent = (cookie: string, url = "https://app.example.com/", headers = {}) =>
  new Request(url, { headers: { cookie, ...headers } });

const open = (source: ZitadelHostedSession, cookie: string) =>
  new ZitadelSessions({ source }).open(sent(cookie));

describe("AHostedSessionNamesItsUser", () => {
  it("reads the identity of the user", async () => {
    const { session, cookies } = await open(hosted().source, `${own}=tok`);
    expect(cookies).toEqual([]);
    expect([session?.userId, session?.identifier, session?.identifierProperty]).toEqual([
      "ada",
      "ada@example.com",
      "email",
    ]);
    expect(session?.display).toBe("Ada");
    expect(session?.accessToken().reveal()).toBe("tok");
  });
});

describe("ProbeVectors", () => {
  it.each(hostedVectors.probe)("judges $name", async ({ status, body, verdict }) => {
    const got = await open(hosted(status, body).source, `${own}=tok`).then(
      ({ session, cookies }) => {
        if (session?.userId === "ada") {
          return "live";
        }
        return cookies[0]?.startsWith(`${own}=; Path=/; Max-Age=0`) ? "refused" : "anonymous";
      },
      (error: { code?: string }) =>
        error.code === "server_unavailable" ? "undecided" : String(error),
    );
    expect(got).toBe(verdict);
  });
});

describe("AServerThatIsNotReachedDecidesNothing", () => {
  it("fails without a cookie to set", async () => {
    const source = new ZitadelHostedSession({
      projectId: ZitadelProjectId.from("abc"),
      projectSecret: ZitadelSecret.from("x"),
      fetch: () => Promise.reject(new Error("down")),
    }).forServer("https://zitadel.example.com", false);
    await expect(open(source, `${own}=tok`)).rejects.toMatchObject({ code: "server_unavailable" });
  });
});

describe("ASessionOfAnotherProjectIsAskedOnce", () => {
  it("remembers the answer in every copy", async () => {
    const { source, calls } = hosted(403, { code: "sess.project_mismatch" });
    const copy = source.forServer("https://zitadel.example.com", false);
    for (const one of [source, copy, source]) {
      await expect(open(one, `${shared}=console`)).resolves.toEqual({
        session: undefined,
        cookies: [],
      });
    }
    expect(calls).toHaveLength(1);
  });
});

describe("ASharedSessionIsCopiedToTheCookieOfTheApplication", () => {
  it("keeps the cookie until the session ends", async () => {
    const { session, cookies } = await open(hosted().source, `${shared}=tok`);
    expect(session?.userId).toBe("ada");
    expect(cookies).toHaveLength(1);
    expect(cookies[0]).toMatch(
      new RegExp(`^${own}=tok; Path=/; Max-Age=[1-9]\\d*; HttpOnly; SameSite=Lax; Secure$`),
    );
  });

  it("is a cookie of the browser session without an end", async () => {
    const { expires_at: _, ...endless } = live;
    const { cookies } = await open(hosted(200, endless).source, `${shared}=tok`);
    expect(cookies).toEqual([`${own}=tok; Path=/; HttpOnly; SameSite=Lax; Secure`]);
  });
});

describe("OnlyARefusedSharedCookieIsCleared", () => {
  it("clears a dead cookie of the server", async () => {
    const { cookies } = await open(hosted(401).source, `${shared}=dead`);
    expect(cookies).toEqual([`${shared}=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure`]);
  });
});

describe("CookieNameVectors", () => {
  it.each(hostedVectors.cookieNames)("names the cookies of $project", (one) => {
    const source = new ZitadelHostedSession({
      projectId: one.project as ZitadelProjectId,
      projectSecret: ZitadelSecret.from("x"),
      fetch,
    }).forServer("https://zitadel.example.com", !one.secure);
    expect(source.cookies()).toEqual({ own: one.name, shared: one.shared });
    expect(source.cookieName).toBe(one.name);
  });
});

describe("TheCookieNameFollowsTheRequest", () => {
  it.each([
    ["loopback http", "http://localhost:3000/", {}, false, "zitadel_session_abc"],
    ["a public host", "http://app.example.com/", {}, false, own],
    [
      "a header that is not trusted",
      "http://localhost:3000/",
      { "x-forwarded-proto": "https" },
      false,
      "zitadel_session_abc",
    ],
    ["a trusted header", "http://localhost:3000/", { "x-forwarded-proto": "https" }, true, own],
    ["another loopback address", "http://127.0.0.2:3000/", {}, false, own],
  ] as const)("names the cookie for %s", (_name, url, headers, trust, want) => {
    const source = hosted().source.forServer("https://zitadel.example.com", false, {
      perRequestOrigin: true,
      trustForwardedHeaders: trust,
    });
    expect(source.cookies(sent("", url, headers)).own).toBe(want);
  });
});

describe("SignOutEndsTheSessionWithItsCSRFToken", () => {
  it("ends it at ZITADEL and clears the cookie", async () => {
    const { source, calls } = hosted();
    await expect(source.signOut(sent(`${own}=tok`))).resolves.toEqual([
      `${own}=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure`,
    ]);
    expect(calls).toContain("DELETE /api/v1/projects/abc/sessions/me");
  });

  it("does the same for a session that it loaded", async () => {
    const { source, calls } = hosted();
    const session = await source.load(sent(`${own}=tok`));
    const cookies = await source.end(session as ZitadelUserSession);
    expect(cookies[0]).toContain(`${own}=; Path=/; Max-Age=0`);
    expect(calls).toContain("DELETE /api/v1/projects/abc/sessions/me");
    await expect(source.save()).resolves.toEqual([]);
  });
});

describe("SignOutRetiresTheSharedSessionOfTheProject", () => {
  const jwt = "eyJhbGciOiJSUzI1NiJ9.e30.sig";

  it.each([
    ["this project", 200, live, "other", 2],
    ["a dead one", 401, {}, "other", 2],
    ["another project", 403, { code: "sess.project_mismatch" }, "other", 1],
    ["no verdict", 500, {}, "other", 1],
    ["a JWT", 401, {}, jwt, 1],
  ] as const)("handles %s", async (_name, status, body, token, cleared) => {
    const cookies = await hosted(status, body).source.signOut(
      sent(`${own}=tok; ${shared}=${token}`),
    );
    expect(cookies).toHaveLength(cleared);
  });
});

describe("AHostedSessionNeedsItsSettings", () => {
  it.each(["projectId", "projectSecret", "fetch"])("needs %s", (name) => {
    const options = {
      projectId: ZitadelProjectId.from("abc"),
      projectSecret: ZitadelSecret.from("x"),
      fetch,
      [name]: undefined,
    };
    expect(() => new ZitadelHostedSession(options)).toThrow(`config_invalid (${name})`);
  });
});

describe("MemoryStoreLimits", () => {
  function record(id: string, userId: string) {
    return {
      id: ZitadelSessionId.from(id),
      userId: ZitadelUserId.from(userId),
      data: "sealed",
      expiresAt: new Date("2100-01-01T00:00:00Z"),
    };
  }

  it("drops the oldest record of a user who holds one hundred", async () => {
    const store = new ZitadelMemoryStore();
    for (let index = 0; index <= 100; index++) {
      await store.create(record(`session-${index}`, "user"));
    }
    expect(await store.read(ZitadelSessionId.from("session-0"))).toBeUndefined();
    expect(await store.read(ZitadelSessionId.from("session-1"))).toBeDefined();
    expect(await store.read(ZitadelSessionId.from("session-100"))).toBeDefined();
  });

  it("drops the oldest record overall when the store is full", async () => {
    const store = new ZitadelMemoryStore();
    for (let index = 0; index < 100_000; index++) {
      await store.create(record(`session-${index}`, `user-${index}`));
    }
    await store.create(record("newest", "user-newest"));
    expect(await store.read(ZitadelSessionId.from("session-0"))).toBeUndefined();
    expect(await store.read(ZitadelSessionId.from("session-1"))).toBeDefined();
    expect(await store.read(ZitadelSessionId.from("newest"))).toBeDefined();
  });
});
