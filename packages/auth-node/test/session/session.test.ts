import { readFileSync } from "node:fs";
import {
  ZitadelSealer,
  ZitadelSecret,
  ZitadelPublicCredential,
} from "../../src/credential/credential.ts";
import { ZitadelV4Dialect } from "../../src/dialect/dialect.ts";
import { ZitadelTokenClient, ZitadelTokenRenewer } from "../../src/grant/grant.ts";
import { parseServerMetadata } from "../../src/metadata/metadata.ts";
import { createServices } from "../../src/port/port.ts";
import {
  decodeSession,
  encodeSession,
  withCookies,
  ZitadelCookieSession,
  ZitadelMemoryStore,
  ZitadelSessions,
  ZitadelStoredSession,
  type ZitadelUserSession,
} from "../../src/session/session.ts";
import { fakeUser, ZitadelFakeIssuer, ZitadelFixedClock } from "../../src/testkit/testkit.ts";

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

describe("ZitadelUserSession", () => {
  it("gives the token until it expires, then try_again", () => {
    const clock = new ZitadelFixedClock();
    const session = user(clock);
    expect(session.accessToken().reveal()).toBe("fake-access-token");
    clock.advance(3600);
    expect(() => session.accessToken()).toThrow("try_again");
  });

  it("needs a login for a resource that it has no token for", () => {
    expect(() => fakeUser().accessTokenFor("https://a" as never)).toThrow("login_required");
  });

  it("round trips the sealed form and hides the tokens when printed", () => {
    const session = user(new ZitadelFixedClock(), { team: "t" as never, amr: ["mfa"] });
    expect(encodeSession(decodeSession(encodeSession(session)) as ZitadelUserSession)).toBe(
      encodeSession(session),
    );
    expect(JSON.stringify(session)).not.toContain("fake-access-token");
    expect(decodeSession("junk")).toBeUndefined();
  });

  it("describes the caller", () => {
    const session = user(new ZitadelFixedClock(), { amr: ["mfa"], actor: "boss" as never });
    expect(session.principal(new ZitadelV4Dialect())).toMatchObject({
      id: "user-1",
      actor: "boss",
      amr: ["mfa"],
    });
  });
});

describe("withCookies", () => {
  it("adds each cookie", () => {
    const response = withCookies(new Response(null, { status: 204 }), ["a=1", "b=2"]);
    expect(response.headers.getSetCookie()).toEqual(["a=1", "b=2"]);
  });
});

describe("ZitadelCookieSession", () => {
  function setup(secure = true) {
    const clock = new ZitadelFixedClock();
    return { clock, source: new ZitadelCookieSession({ sealer, lifetime, clock, secure }) };
  }

  it("keeps the session in one protected cookie", async () => {
    const { clock, source } = setup();
    const cookies = await source.save(user(clock));
    expect(cookies[0]).toMatch(
      /^__Host-zitadel-session=.*; Path=\/; Max-Age=3600; HttpOnly; SameSite=Lax; Secure$/,
    );
    await expect(source.load(request(cookies))).resolves.toMatchObject({ userId: "user-1" });
  });

  it("has no prefix over http", async () => {
    const { clock, source } = setup(false);
    const [cookie] = await source.save(user(clock));
    expect(cookie).toMatch(/^zitadel-session=/);
    expect(cookie).not.toContain("Secure");
  });

  it("splits a large session and clears unused chunks", async () => {
    const { clock, source } = setup();
    const large = await source.save(user(clock, { claims: { big: "x".repeat(6000) } }));
    expect(large.filter((one) => /session\.\d=[^;]/.test(one))).toHaveLength(3);
    const loaded = (await source.load(request(large))) as ZitadelUserSession;
    expect(loaded.claims.big).toHaveLength(6000);
    const small = await source.save(loaded.with({ claims: {} }));
    expect(small.filter((one) => one.includes("Max-Age=0"))).toHaveLength(3);
  });

  it("refuses a session that is too large", async () => {
    const { clock, source } = setup();
    const huge = user(clock, { claims: { big: "x".repeat(40_000) } });
    await expect(source.save(huge)).rejects.toMatchObject({ code: "session_too_large" });
  });

  it.each([600, 3600])("ends after %s seconds without use", async (seconds) => {
    const { clock, source } = setup();
    const cookies = await source.save(user(clock));
    clock.advance(seconds);
    await expect(source.load(request(cookies))).resolves.toBeUndefined();
  });

  it("treats a changed cookie as no session", async () => {
    const { source } = setup();
    await expect(source.load(request(["__Host-zitadel-session=abc"]))).resolves.toBeUndefined();
  });
});

describe("ZitadelStoredSession", () => {
  function setup() {
    const clock = new ZitadelFixedClock();
    const store = new ZitadelMemoryStore();
    return { clock, store, source: new ZitadelStoredSession({ store, sealer, lifetime, clock }) };
  }

  it("keeps only the ID in the cookie and never revives a deleted session", async () => {
    const { clock, store, source } = setup();
    const session = user(clock);
    const cookies = await source.save(session);
    expect(cookies[0]?.length).toBeLessThan(200);
    await expect(source.load(request(cookies))).resolves.toMatchObject({ userId: "user-1" });
    await store.deleteByUser(session.userId);
    await expect(source.load(request(cookies))).resolves.toBeUndefined();
    await expect(source.save(session)).rejects.toMatchObject({ code: "login_required" });
  });

  it("deletes the record at the end", async () => {
    const { clock, store, source } = setup();
    const session = user(clock);
    await source.save(session);
    await source.end(session);
    await expect(store.read(session.id)).resolves.toBeUndefined();
  });

  it("maps a failing store", async () => {
    const { clock, store, source } = setup();
    vi.spyOn(store, "create").mockRejectedValue(new Error("down"));
    await expect(source.save(user(clock))).rejects.toMatchObject({ code: "store_unavailable" });
  });

  it("offers the index of its store", () => {
    expect(setup().source.index).toBeDefined();
  });
});

describe("ZitadelSessions", () => {
  async function setup(stored = false) {
    const issuer = await ZitadelFakeIssuer.create();
    const clock = issuer.clock;
    const services = createServices({ fetch: issuer.fetch, clock });
    const client = new ZitadelTokenClient({
      metadata: async () =>
        parseServerMetadata(
          { issuer: issuer.issuer, token_endpoint: `${issuer.issuer}/token` },
          issuer.issuer,
        ),
      credential: new ZitadelPublicCredential("c" as never),
      services,
    });
    const source = stored
      ? new ZitadelStoredSession({ store: new ZitadelMemoryStore(), sealer, lifetime, clock })
      : new ZitadelCookieSession({ sealer, lifetime, clock });
    const sessions = new ZitadelSessions({
      source,
      renewer: new ZitadelTokenRenewer(client, sealer, services),
      clock,
      loginUrl: () => new URL("https://app.example/auth/login"),
    });
    const session = user(clock);
    const expiring = session.with({
      tokens: {
        ...session.tokens,
        expiresAt: new Date(clock.now().getTime() + 10_000),
        refreshToken: { reveal: () => "r" } as never,
      },
    });
    return { issuer, clock, sessions, cookies: await sessions.save(expiring) };
  }

  const refused = () => Response.json({ error: "invalid_grant" }, { status: 400 });

  it("renews an expiring token and returns the new cookie", async () => {
    const { sessions, cookies } = await setup();
    const opened = await sessions.open(request(cookies));
    expect(opened.session?.accessToken().reveal()).not.toBe("fake-access-token");
    expect(opened.cookies).not.toHaveLength(0);
  });

  it("keeps the session when the server is down", async () => {
    const { issuer, clock, sessions, cookies } = await setup();
    issuer.answers.set("/token", () => new Response(null, { status: 503 }));
    const opened = await sessions.open(request(cookies));
    expect(opened.session?.accessToken().reveal()).toBe("fake-access-token");
    clock.advance(20);
    const later = await sessions.open(request(cookies));
    expect(() => later.session?.accessToken()).toThrow("server_unavailable");
  });

  it.each([
    [20, "try_again"],
    [90, "login_required"],
  ])("never deletes the cookie after a refusal, %s s later gives %s", async (seconds, code) => {
    const { issuer, clock, sessions, cookies } = await setup();
    issuer.answers.set("/token", refused);
    clock.advance(seconds);
    const { session } = await sessions.open(request(cookies));
    expect(() => session?.accessToken()).toThrow(code);
  });

  it("ends a stored session after a refusal", async () => {
    const { issuer, sessions, cookies } = await setup(true);
    issuer.answers.set("/token", refused);
    await expect(sessions.open(request(cookies))).rejects.toMatchObject({
      code: "renewal_refused",
    });
    await expect(sessions.load(request(cookies))).resolves.toBeUndefined();
  });

  it("renews a stored session once for parallel requests and saves it", async () => {
    const { issuer, sessions, cookies } = await setup(true);
    await Promise.all([sessions.open(request(cookies)), sessions.open(request(cookies))]);
    expect(issuer.requests.filter((one) => one.url.pathname === "/token")).toHaveLength(1);
    const after = await sessions.load(request(cookies));
    expect(after?.tokens.refreshToken?.reveal()).toBe("refresh-1");
  });

  it("saves the renewed tokens of a stored session when the caller has left", async () => {
    const { sessions, cookies } = await setup(true);
    const aborted = new AbortController();
    const open = sessions.open(request(cookies), { signal: aborted.signal });
    setTimeout(() => aborted.abort(), 0);
    await open.catch(() => undefined);
    await sessions.open(request(cookies));
    const after = await sessions.load(request(cookies));
    expect(after?.tokens.refreshToken?.reveal()).toBe("refresh-1");
  });

  it("does not renew on load, so that no cookie is lost", async () => {
    const { issuer, sessions, cookies } = await setup();
    await sessions.load(request(cookies));
    expect(issuer.requests).toHaveLength(0);
  });

  it("switches only to the active team without a new login", async () => {
    const { sessions } = await setup();
    const session = fakeUser({ team: "a" as never });
    await expect(sessions.switchTeam(session, "a" as never)).resolves.toBe(session);
    await expect(sessions.switchTeam(session, "b" as never)).rejects.toMatchObject({
      code: "login_required",
    });
  });
});

describe("the shared session with requested resources", () => {
  it("keeps each entry of another library", async () => {
    const file = JSON.parse(
      readFileSync(
        new URL("../../../auth-testdata/vectors/resources.json", import.meta.url),
        "utf8",
      ),
    ) as {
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
