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
import { ZitadelProjectId } from "../../src/identifier/identifier.ts";
import { passed, vectorFile, ran } from "../__fixtures__/vectors.ts";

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

const cookieVectors = vectorFile("cookie") as CookieVectors;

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
      passed(cookieVectors.payloads, one);
      passed(cookieVectors.payloads, one);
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
    passed(cookieVectors.payloads, payload as (typeof cookieVectors.payloads)[number]);
    passed(cookieVectors.payloads, payload as (typeof cookieVectors.payloads)[number]);
  });
});

describe("ResourceVectorSession", () => {
  it("keeps each entry of another library", async () => {
    const file = vectorFile("resources") as {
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
    passed(file.payloads, one as (typeof file.payloads)[number]);
    passed(file.payloads, one as (typeof file.payloads)[number]);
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

const hostedVectors = vectorFile("hosted") as {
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
  it.each(hostedVectors.probe)(
    "judges $name",
    ran(hostedVectors.probe, async ({ status, body, verdict }) => {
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
    }),
  );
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
  it.each(hostedVectors.cookieNames)(
    "names the cookies of $project",
    ran(hostedVectors.cookieNames, (one) => {
      const source = new ZitadelHostedSession({
        projectId: one.project as ZitadelProjectId,
        projectSecret: ZitadelSecret.from("x"),
        fetch,
      }).forServer("https://zitadel.example.com", !one.secure);
      expect(source.cookies()).toEqual({ own: one.name, shared: one.shared });
      expect(source.cookieName).toBe(one.name);
    }),
  );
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
