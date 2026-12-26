import { ZitadelAuthError } from "../../src/failure/failure.ts";
import { vi } from "vitest";
import { ZitadelAuth } from "../../src/auth.ts";
import { wrap, ZitadelAllGuards, type ZitadelGuard } from "../../src/guard/guard.ts";
import { ZitadelRole } from "../../src/identifier/identifiers.ts";
import { fakeUser, ZitadelFakeIssuer } from "../../src/testkit/testkit.ts";

const url = "https://app.example.com/orders?a=1";

async function setup(session: Parameters<typeof fakeUser>[0] = {}) {
  const issuer = await ZitadelFakeIssuer.create();
  const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
  const user = fakeUser({ clock: issuer.clock, ...session });
  const cookie = (await auth.sessions.save(user)).map((one) => one.split(";")[0]).join("; ");
  const expectation = {
    issuer: issuer.issuer as never,
    audiences: [issuer.clientId as never] as [never],
  };
  const call = (guard: ZitadelGuard, headers: Record<string, string> = {}) =>
    wrap(
      guard,
      async (_request, { principal }) => new Response(principal?.id),
    )(new Request(url, { headers }));
  return { issuer, auth, cookie, call, expectation };
}

const admin = ZitadelRole.from("admin");
const roles = { "urn:zitadel:iam:org:project:roles": { admin: { t: "x" } } };

describe("login and reject guards", () => {
  it("lets a session through", async () => {
    const { auth, call, cookie } = await setup();
    const response = await call(auth.guards.login(), { cookie });
    expect(await response.text()).toBe("user-1");
  });

  it("sends a user without a session to the login", async () => {
    const { auth, call } = await setup();
    const response = await call(auth.guards.login());
    expect(response.status).toBe(302);
    expect(response.headers.get("location")).toContain("/authorize?");
    expect(response.headers.getSetCookie()[0]).toContain("zitadel-attempt");
  });

  it("answers 401 on an API route", async () => {
    const { auth, call } = await setup();
    const response = await call(auth.guards.reject());
    expect(response.status).toBe(401);
    expect(response.headers.get("www-authenticate")).toBe("Bearer");
  });

  it("accepts a service token only where services are callers", async () => {
    const { auth, call, issuer, expectation } = await setup();
    issuer.claims = { sub: "svc", client_id: "svc" };
    const authorization = `Bearer ${await issuer.token()}`;
    const open = auth.guards.reject({ callers: ["user", "service"], expectation });
    expect(await (await call(open, { authorization })).text()).toBe("svc");
    const users = auth.guards.reject({ expectation });
    expect((await call(users, { authorization })).status).toBe(403);
  });

  it("refuses to build for services without an expectation", async () => {
    const { auth } = await setup();
    expect(() => auth.guards.reject({ callers: ["service"] })).toThrow(
      "config_invalid (expectation)",
    );
  });
});

describe("permission guard", () => {
  it.each([
    [{ team: "t", claims: roles }, 200],
    [{ team: "other", claims: roles }, 403],
    [{}, 403],
  ])("answers %j with %s", async (session, status) => {
    const { auth, call, cookie } = await setup(session as never);
    expect((await call(auth.guards.role(admin), { cookie })).status).toBe(status);
  });

  it("refuses to build for an action without a decider", async () => {
    const { auth } = await setup();
    const { ZitadelAction } = await import("../../src/permission/permission.ts");
    expect(() => auth.guards.permission(ZitadelAction.from("read"))).toThrow(
      "config_invalid (decider)",
    );
  });
});

describe("assurance and actor guards", () => {
  it("answers an API caller with a challenge after the guard of the API", async () => {
    const { auth, issuer, expectation, call } = await setup();
    const api = auth.guards.reject({ expectation });
    const token = await issuer.token({ sub: "ada", aud: [issuer.clientId], amr: ["pwd"] });
    const response = await call(auth.guards.stepUp({ mfa: true }, api), {
      authorization: `Bearer ${token}`,
    });
    expect(response.headers.get("www-authenticate")).toContain("insufficient_user_authentication");
  });

  it("starts a new login for a web session that is too weak", async () => {
    const { auth, call, cookie } = await setup();
    const response = await call(auth.guards.stepUp({ mfa: true }), { cookie });
    expect(response.headers.get("location")).toContain("acr_values=mfa");
  });

  it("lets a strong enough login pass", async () => {
    const { auth, call, cookie } = await setup({ amr: ["mfa"] });
    expect((await call(auth.guards.stepUp({ mfa: true }), { cookie })).status).toBe(200);
  });

  it("refuses a caller that acts for another person", async () => {
    const { auth, call, cookie } = await setup({ actor: "boss" as never });
    expect((await call(auth.guards.actor(), { cookie })).status).toBe(403);
    expect((await call(auth.guards.actor({ allowed: ["boss" as never] }), { cookie })).status).toBe(
      200,
    );
  });
});

describe("ZitadelAllGuards", () => {
  it("stops at the first guard that does not proceed", async () => {
    const second = vi.fn<ZitadelGuard["decide"]>();
    const refusing: ZitadelGuard = {
      decide: async () => ({
        kind: "refuse",
        status: 403,
        code: "permission_missing",
        headers: new Headers(),
      }),
    };
    const { call } = await setup();
    expect((await call(new ZitadelAllGuards(refusing, { decide: second }))).status).toBe(403);
    expect(second).not.toHaveBeenCalled();
  });

  it("refuses an empty list", () => {
    expect(() => new ZitadelAllGuards()).toThrow("config_invalid (guards)");
  });
});

describe("guards of an API", () => {
  it("answers a session that cannot be renewed with 401", async () => {
    const { auth, call } = await setup();
    vi.spyOn(auth.sessions, "open").mockRejectedValue(new ZitadelAuthError("renewal_refused", {}));
    expect((await call(auth.guards.reject())).status).toBe(401);
  });

  it("names a bad bearer token in the challenge", async () => {
    const { auth, call, expectation } = await setup();
    const response = await call(auth.guards.reject({ expectation }), {
      authorization: "Bearer nonsense",
    });
    expect(response.headers.get("www-authenticate")).toBe('Bearer error="invalid_token"');
  });

  it("checks the caller of the guard before it", async () => {
    const { auth, issuer, call, expectation } = await setup();
    const token = await issuer.token({ sub: "ada", aud: [issuer.clientId], amr: ["pwd"] });
    const guard = new ZitadelAllGuards(
      auth.guards.reject({ expectation }),
      auth.guards.stepUp({ mfa: true }),
    );
    const response = await call(guard, { authorization: `Bearer ${token}` });
    expect(response.headers.get("www-authenticate")).toContain("insufficient_user_authentication");
  });

  it.each([
    ["login", (guards: ZitadelAuth["guards"]) => guards.login(), {}],
    ["step-up", (guards: ZitadelAuth["guards"]) => guards.stepUp({ mfa: true }), "session"],
  ])("does not send a POST to the login page: %s", async (_name, guard, kind) => {
    const { auth, cookie } = await setup();
    const response = await wrap(
      guard(auth.guards),
      async () => new Response(),
    )(new Request(url, { method: "POST", headers: kind === "session" ? { cookie } : {} }));
    expect(response.status).toBe(401);
  });
});
