import {
  ZitadelSealer,
  ZitadelSecret,
  ZitadelPublicCredential,
} from "../../src/credential/credential.ts";
import { ZitadelV4Dialect } from "../../src/dialect/dialect.ts";
import { ZitadelTokenClient, ZitadelTokenRenewer } from "../../src/grant/grant.ts";
import { parseServerMetadata } from "../../src/metadata/metadata.ts";
import { createServices } from "../../src/port/port.ts";
import { ZitadelSessions, type ZitadelUserSession } from "../../src/session/session.ts";
import {
  ZitadelCookieSession,
  ZitadelMemoryStore,
  ZitadelStoredSession,
} from "../../src/session/sources.ts";
import { fakeUser, ZitadelFixedClock } from "../../src/testkit/fakes.ts";
import { ZitadelFakeIssuer } from "../../src/testkit/issuer.ts";
import { ZitadelScope } from "../../src/identifier/identifier.ts";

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

async function openSessions(stored = false) {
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

describe("FreshRenews", () => {
  it("renews an expiring token and returns the new cookie", async () => {
    const { sessions, cookies } = await openSessions();
    const opened = await sessions.open(request(cookies));
    expect(opened.session?.accessToken().reveal()).not.toBe("fake-access-token");
    expect(opened.cookies).not.toHaveLength(0);
  });

  it("keeps the session when the server is down", async () => {
    const { issuer, clock, sessions, cookies } = await openSessions();
    issuer.answers.set("/token", () => new Response(null, { status: 503 }));
    const opened = await sessions.open(request(cookies));
    expect(opened.session?.accessToken().reveal()).toBe("fake-access-token");
    clock.advance(20);
    const later = await sessions.open(request(cookies));
    expect(() => later.session?.accessToken()).toThrow("server_unavailable");
  });

  it("writes no cookie when the server is down, so the old tokens are not saved again", async () => {
    const { issuer, sessions, cookies } = await openSessions();
    issuer.answers.set("/token", () => new Response(null, { status: 503 }));
    const opened = await sessions.open(request(cookies));
    expect(opened.cookies).toEqual([]);
  });

  it("renews a stored session once for parallel requests and saves it", async () => {
    const { issuer, sessions, cookies } = await openSessions(true);
    await Promise.all([sessions.open(request(cookies)), sessions.open(request(cookies))]);
    expect(issuer.requests.filter((one) => one.url.pathname === "/token")).toHaveLength(1);
    const after = await sessions.load(request(cookies));
    expect(after?.tokens.refreshToken?.reveal()).toBe("refresh-1");
  });

  it("saves the renewed tokens of a stored session when the caller has left", async () => {
    const { sessions, cookies } = await openSessions(true);
    const aborted = new AbortController();
    const open = sessions.open(request(cookies), { signal: aborted.signal });
    setTimeout(() => aborted.abort(), 0);
    await open.catch(() => undefined);
    await sessions.open(request(cookies));
    const after = await sessions.load(request(cookies));
    expect(after?.tokens.refreshToken?.reveal()).toBe("refresh-1");
  });

  it("does not renew on load, so that no cookie is lost", async () => {
    const { issuer, sessions, cookies } = await openSessions();
    await sessions.load(request(cookies));
    expect(issuer.requests).toHaveLength(0);
  });
});

describe("PrincipalAndContext", () => {
  it("describes the caller", () => {
    const session = user(new ZitadelFixedClock(), { amr: ["mfa"], actor: "boss" as never });
    expect(session.principal(new ZitadelV4Dialect())).toMatchObject({
      id: "user-1",
      actor: "boss",
      amr: ["mfa"],
    });
  });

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
});

describe("RefusedRenewalEndsAStoredSession", () => {
  it("ends a stored session after a refusal", async () => {
    const { issuer, sessions, cookies } = await openSessions(true);
    issuer.answers.set("/token", refused);
    await expect(sessions.open(request(cookies))).rejects.toMatchObject({
      code: "renewal_refused",
    });
    await expect(sessions.load(request(cookies))).resolves.toBeUndefined();
  });
});

describe("RefusedRenewalKeepsTheCookie", () => {
  it.each([
    [20, "try_again"],
    [90, "login_required"],
  ])("never deletes the cookie after a refusal, %s s later gives %s", async (seconds, code) => {
    const { issuer, clock, sessions, cookies } = await openSessions();
    issuer.answers.set("/token", refused);
    clock.advance(seconds);
    const { session, cookies: written } = await sessions.open(request(cookies));
    expect(() => session?.accessToken()).toThrow(code);
    expect(written).toEqual([]);
  });

  it("ends a login without a refresh token with its token", async () => {
    const { clock, sessions } = await openSessions();
    const last = user(clock);
    const cookies = await sessions.save(
      last.with({ tokens: { ...last.tokens, expiresAt: clock.now(), refreshToken: undefined } }),
    );
    await expect(sessions.open(request(cookies))).resolves.toMatchObject({ session: undefined });
  });
});

describe("ExpiredSessionClearsItsCookie", () => {
  it("clears the cookie of an expired session", async () => {
    const { clock, sessions, cookies } = await openSessions();
    clock.advance(600);
    const opened = await sessions.open(request(cookies));
    expect(opened.session).toBeUndefined();
    expect(opened.cookies).toHaveLength(10);
    expect(opened.cookies[0]).toBe(
      "__Host-zitadel-session=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure",
    );
  });

  it("clears the cookie of an expired stored session", async () => {
    const { clock, sessions, cookies } = await openSessions(true);
    clock.advance(600);
    await expect(sessions.open(request(cookies))).resolves.toEqual({
      session: undefined,
      cookies: ["__Host-zitadel-session=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure"],
    });
  });
});

describe("SwitchTeam", () => {
  it("switches only to the active team without a new login", async () => {
    const { sessions } = await openSessions();
    const session = fakeUser({ team: "a" as never });
    await expect(sessions.switchTeam(session, "a" as never)).resolves.toBe(session);
    await expect(sessions.switchTeam(session, "b" as never)).rejects.toMatchObject({
      code: "login_required",
    });
  });
});

describe("TheGrantedScopesOfASessionAreThoseOfItsPrincipal", () => {
  it("gives the principal the granted scopes", () => {
    const base = user(new ZitadelFixedClock());
    const session = base.with({
      tokens: { ...base.tokens, scopes: [ZitadelScope.from("orders:read")] },
    });
    const principal = session.principal(new ZitadelV4Dialect());
    expect(principal.hasScope(ZitadelScope.from("orders:read"))).toBe(true);
    expect(principal.hasScope(ZitadelScope.from("orders:write"))).toBe(false);
  });
});
