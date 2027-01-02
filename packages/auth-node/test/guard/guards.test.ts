import { ZitadelAuth } from "../../src/auth.ts";
import type { ZitadelAuthConfig } from "../../src/config/config.ts";
import { ZitadelSecret } from "../../src/credential/credential.ts";
import { ZitadelAuthError } from "../../src/failure/failure.ts";
import { wrap, type ZitadelGuard } from "../../src/guard/guard.ts";
import {
  ZitadelActorGuard,
  ZitadelAllGuards,
  ZitadelGuards,
  ZitadelRejectGuard,
} from "../../src/guard/guards.ts";
import { ZitadelAccessToken } from "../../src/credential/credential.ts";
import { ZitadelPrincipal, ZitadelV4Dialect } from "../../src/dialect/dialect.ts";
import { ZitadelMemoryCache, systemClock } from "../../src/port/port.ts";
import { ZitadelDPoPChecker, ZitadelDPoPSender } from "../../src/proof/dpop.ts";
import { ZitadelReplayGuard } from "../../src/proof/replay.ts";
import {
  ZitadelProjectId,
  ZitadelResourceUrl,
  ZitadelRole,
  ZitadelScope,
} from "../../src/identifier/identifier.ts";
import { ZitadelAction, ZitadelObjectRef } from "../../src/permission/permission.ts";
import type { ZitadelAuthOptions } from "../../src/options.ts";
import { fakeSigner, fakeUser } from "../../src/testkit/fakes.ts";
import { ZitadelFakeIssuer } from "../../src/testkit/issuer.ts";
import { diagnostics, type ZitadelOperation } from "../../src/telemetry/channel.ts";

const url = "https://app.example.com/orders?a=1";

async function setup(
  session: Parameters<typeof fakeUser>[0] = {},
  options: ZitadelAuthOptions = {},
  config: Partial<ZitadelAuthConfig> = {},
) {
  const issuer = await ZitadelFakeIssuer.create();
  const auth = new ZitadelAuth(issuer.config(config), {
    fetch: issuer.fetch,
    clock: issuer.clock,
    ...options,
  });
  const user = fakeUser({ clock: issuer.clock, ...session });
  const cookie = (await auth.sessions.save(user)).map((one) => one.split(";")[0]).join("; ");
  const expectation = {
    issuer: issuer.issuer as never,
    audiences: [issuer.clientId as never] as [never],
  };
  const call = (guard: ZitadelGuard, headers: Record<string, string> = {}, method = "GET") =>
    wrap(
      guard,
      async (_request, { principal }) => new Response(principal?.id),
    )(new Request(url, { headers: { accept: "text/html", ...headers }, method }));
  return { issuer, auth, cookie, call, expectation };
}

const admin = ZitadelRole.from("admin");
const roles = {
  "urn:zitadel:iam:org:project:roles": { admin: { t: "x" } },
  roles: ["admin"],
  team_id: "t",
};

const session = { team: "t" as never, claims: { ...roles, scope: "orders:read" } };
const apiToken = (issuer: ZitadelFakeIssuer) =>
  issuer.token({ sub: "ada", aud: [issuer.clientId], amr: ["pwd"] });

describe("BuiltInGuards", () => {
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

  it("accepts a session on an API route", async () => {
    const { auth, call, cookie } = await setup();
    expect((await call(auth.guards.reject(), { cookie })).status).toBe(200);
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

  it("answers an API caller with a challenge after the guard of the API", async () => {
    const { auth, issuer, expectation, call } = await setup();
    const api = auth.guards.reject({ expectation });
    const response = await call(auth.guards.stepUp({ mfa: true }, api), {
      authorization: `Bearer ${await apiToken(issuer)}`,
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

  it("refuses to build a step up with a maximum age of 0", async () => {
    const { auth } = await setup();
    expect(() => auth.guards.stepUp({ maxAgeSeconds: 0 })).toThrow("config_invalid");
  });

  it("passes a request that every guard passes", async () => {
    const { auth, call, cookie } = await setup(session);
    const all = new ZitadelAllGuards(auth.guards.login(), auth.guards.role(admin));
    expect((await call(all, { cookie })).status).toBe(200);
  });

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

  it("answers an ambiguous bearer with 400", async () => {
    const { auth, call, expectation, cookie } = await setup();
    const response = await call(auth.guards.reject({ expectation }), {
      authorization: "Bearer a b",
      cookie,
    });
    expect([response.status, response.headers.get("www-authenticate")]).toEqual([
      400,
      'Bearer error="invalid_request"',
    ]);
  });

  it("checks the caller of the guard before it", async () => {
    const { auth, issuer, call, expectation } = await setup();
    const guard = new ZitadelAllGuards(
      auth.guards.reject({ expectation }),
      auth.guards.stepUp({ mfa: true }),
    );
    const response = await call(guard, { authorization: `Bearer ${await apiToken(issuer)}` });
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

  const caller = (id: string) =>
    new ZitadelPrincipal({ kind: "user", id: id as never, amr: ["mfa"] });
  const passing = (id?: string) => {
    const decide = vi.fn<ZitadelGuard["decide"]>(async () => ({
      kind: "proceed",
      ...(id !== undefined && { principal: caller(id) }),
    }));
    return { decide };
  };

  it("runs the inner guard also with a caller that a middleware found", async () => {
    const { auth } = await setup();
    const inner = passing();
    const guard = auth.guards.stepUp({ mfa: true }, inner);
    const result = await guard.decide(new Request(url), {
      principal: caller("a"),
      signal: new AbortController().signal,
    });
    expect(inner.decide).toHaveBeenCalledTimes(1);
    expect(result.kind).toBe("refuse");
  });

  it("hands a caller of All only to the guard that found it", async () => {
    const { auth, call } = await setup();
    const inner = passing("a");
    const other = passing("b");
    const all = new ZitadelAllGuards(
      inner,
      auth.guards.stepUp({ mfa: true }, inner),
      auth.guards.stepUp({ mfa: true }, other),
    );
    expect((await call(all)).status).toBe(403);
    expect(inner.decide).toHaveBeenCalledTimes(1);
    expect(other.decide).toHaveBeenCalledTimes(1);
  });

  it("lets a login guard inside All take the checked token caller", async () => {
    const { auth, call, issuer, expectation } = await setup();
    const all = new ZitadelAllGuards(auth.guards.reject({ expectation }), auth.guards.actor());
    const authorization = `Bearer ${await apiToken(issuer)}`;
    expect((await call(all, { authorization })).status).toBe(200);
  });

  it("does not let a service caller pass a login guard inside All", async () => {
    const { auth, call, issuer, expectation } = await setup();
    issuer.claims = { sub: "svc", client_id: "svc" };
    const authorization = `Bearer ${await issuer.token()}`;
    const all = new ZitadelAllGuards(
      auth.guards.reject({ callers: ["user", "service"], expectation }),
      auth.guards.login(),
    );
    expect((await call(all, { authorization })).status).not.toBe(200);
  });

  it("applies the callers of a later API guard to the checked caller", async () => {
    const { auth, call, issuer, expectation } = await setup();
    issuer.claims = { sub: "svc", client_id: "svc" };
    const authorization = `Bearer ${await issuer.token()}`;
    const both = auth.guards.reject({ callers: ["user", "service"], expectation });
    const users = auth.guards.stepUp({ mfa: true }, auth.guards.reject({ expectation }));
    const response = await call(new ZitadelAllGuards(both, users), { authorization });
    expect(response.status).toBe(403);
    expect(response.headers.get("www-authenticate")).toBeNull();
  });

  it("gives a guard without sessions no caller of a session", async () => {
    const { auth, call, cookie } = await setup();
    const tokenOnly = new ZitadelRejectGuard({} as never);
    const all = new ZitadelAllGuards(
      auth.guards.login(),
      auth.guards.stepUp({ mfa: true }, tokenOnly),
    );
    expect((await call(all, { cookie })).status).toBe(401);
  });

  it("refuses a guard that finds another caller", async () => {
    const { call } = await setup();
    const all = new ZitadelAllGuards(passing("a"), passing("b"));
    expect((await call(all)).status).toBe(403);
  });

  it.each<[string, Record<string, string>, string, number]>([
    ["a read of another site", { "sec-fetch-site": "cross-site" }, "GET", 200],
    ["a write of the own page", { "sec-fetch-site": "same-origin" }, "POST", 200],
    ["a write that the user typed", { "sec-fetch-site": "none" }, "POST", 200],
    ["a write without a browser", {}, "DELETE", 200],
    ["a write of the own origin", { origin: "https://app.example.com" }, "PUT", 200],
    ["a write of a sibling subdomain", { "sec-fetch-site": "same-site" }, "POST", 403],
    ["a write of another site", { "sec-fetch-site": "cross-site" }, "PATCH", 403],
    ["a write of another origin", { origin: "https://evil.example.com" }, "POST", 403],
    ["a write of an opaque origin", { origin: "null" }, "POST", 403],
  ])("answers %s with a session", async (_name, headers, method, status) => {
    const { auth, call, cookie } = await setup();
    for (const guard of [auth.guards.login(), auth.guards.reject()]) {
      expect((await call(guard, { cookie, ...headers }, method)).status).toBe(status);
    }
  });

  it("lets a token write from another site", async () => {
    const { auth, call, issuer, expectation } = await setup();
    const headers = {
      authorization: `Bearer ${await apiToken(issuer)}`,
      "sec-fetch-site": "cross-site",
    };
    expect((await call(auth.guards.reject({ expectation }), headers, "POST")).status).toBe(200);
  });

  it("gives All no caller that only a middleware found", async () => {
    const { auth } = await setup();
    const guard = auth.guards.stepUp({ mfa: true }, new ZitadelAllGuards(passing()));
    const result = await guard.decide(new Request(url), {
      principal: caller("a"),
      signal: new AbortController().signal,
    });
    expect(result.kind).toBe("refuse");
  });
});

describe("ActorGuard", () => {
  it("refuses a caller that acts for another person", async () => {
    const { auth, call, cookie } = await setup({ actor: "boss" as never });
    expect((await call(auth.guards.actor(), { cookie })).status).toBe(403);
    expect((await call(auth.guards.actor({ allowed: ["boss" as never] }), { cookie })).status).toBe(
      200,
    );
  });

  it("lets a caller that acts for nobody pass", async () => {
    const { auth, call, cookie } = await setup();
    expect((await call(auth.guards.actor(), { cookie })).status).toBe(200);
  });

  it("refuses an actor that is not allowed", async () => {
    const { auth, call, cookie } = await setup({ actor: "eve" as never });
    const guard = auth.guards.actor({ allowed: ["support" as never] });
    expect((await call(guard, { cookie })).status).toBe(403);
  });

  it("refuses when the inner guard passes without a caller", async () => {
    const { call } = await setup();
    const nobody: ZitadelGuard = { decide: async () => ({ kind: "proceed" }) };
    expect((await call(new ZitadelActorGuard(nobody))).status).toBe(403);
  });
});

describe("ARefusalWithoutACauseIsRecorded", () => {
  it("records the code on the span of the guard", async () => {
    const { auth, call, cookie } = await setup();
    const codes: unknown[] = [];
    const channel = diagnostics()?.tracingChannel<string, ZitadelOperation>("zitadel.guard.decide");
    const listeners = {
      start: () => undefined,
      end: () => undefined,
      asyncStart: () => undefined,
      asyncEnd: (operation: ZitadelOperation) =>
        codes.push(operation.attributes["zitadel.error.code"]),
      error: () => undefined,
    };
    channel?.subscribe(listeners);
    try {
      expect((await call(auth.guards.role(admin), { cookie })).status).toBe(403);
    } finally {
      channel?.unsubscribe(listeners);
    }
    // A runtime without diagnostics channels records nothing.
    if (channel !== undefined) {
      expect(codes).toEqual(["permission_missing"]);
    }
  });
});

describe("PermissionGuard", () => {
  const object = new ZitadelObjectRef("order", "1");
  const edit = ZitadelAction.from("edit");
  const decides = (allowed: boolean) => ({
    decide: async (questions: readonly unknown[]) => questions.map(() => ({ allowed })),
  });
  const failing = (error: Error) => ({ decide: () => Promise.reject(error) });

  it.each([
    ["orders:read", 200],
    ["admin", 403],
  ])("answers the scope %s with %s", async (scope, status) => {
    const { auth, call, cookie } = await setup(session);
    const guard = auth.guards.scope(ZitadelScope.from(scope));
    expect((await call(guard, { cookie })).status).toBe(status);
  });

  it.each([
    ["allows", decides(true), undefined, 200],
    ["refuses", decides(false), undefined, 403],
    ["allows for an object", decides(true), object, 200],
    ["is down", failing(new ZitadelAuthError("server_unavailable", {})), undefined, 503],
    ["is broken", failing(new Error("boom")), undefined, 403],
  ])("follows a decider that %s", async (_name, decider, on, status) => {
    const { auth, call, cookie } = await setup(session, { decider });
    expect((await call(auth.guards.permission(edit, on), { cookie })).status).toBe(status);
  });

  it("refuses to build for an action without a decider", async () => {
    const { auth } = await setup();
    expect(() => auth.guards.permission(ZitadelAction.from("read"))).toThrow(
      "config_invalid (decider)",
    );
  });
});

describe("ARoleGuardNeedsATeam", () => {
  it.each([
    [{ team: "t", claims: roles }, 200],
    [{ team: "other", claims: roles }, 403],
    [{}, 403],
    [{ claims: roles }, 403],
  ])("answers %j with %s", async (fields, status) => {
    const { auth, call, cookie } = await setup(fields as never, {
      dialect: new ZitadelV4Dialect(),
    });
    expect((await call(auth.guards.role(admin), { cookie })).status).toBe(status);
  });

  it("looks at the named team", async () => {
    const { auth, call, cookie } = await setup(session);
    const guard = auth.guards.role(admin, { team: "other" as never });
    expect((await call(guard, { cookie })).status).toBe(403);
  });
});

// An application of the hosted mode. The server answers each probe with the
// status, and with a user of the project on 200.
function hosted(status: number, config: Partial<ZitadelAuthConfig> = {}) {
  const auth = new ZitadelAuth(
    {
      issuer: "https://id.example.com" as never,
      projectId: ZitadelProjectId.from("abc"),
      projectSecret: ZitadelSecret.from("x"),
      ...config,
    },
    {
      fetch: async () =>
        Response.json({ session_id: "s", project_id: "abc", user_id: "ada" }, { status }),
    },
  );
  const decide = (guard: ZitadelGuard, target: string, method = "GET") =>
    wrap(
      guard,
      async (_request, { principal }) => new Response(principal?.id ?? "nobody"),
    )(
      new Request(`https://app.example.com${target}`, {
        method,
        headers: { accept: "text/html", cookie: "__Host-zitadel_session_abc=tok" },
      }),
    );
  return { guards: auth.guards, decide };
}

describe("AHostedUserPassesTheLoginGuard", () => {
  it("names the caller", async () => {
    const { guards, decide } = hosted(200);
    await expect((await decide(guards.login(), "/a")).text()).resolves.toBe("ada");
  });
});

describe("AHostedGuardSendsToTheLoginPage", () => {
  it("keeps the requested page and clears the refused cookie", async () => {
    const { guards, decide } = hosted(401, { signIn: { teamId: "acme" } });
    const response = await decide(guards.login(), "/reports?tab=open");
    expect(response.status).toBe(302);
    expect(response.headers.get("location")).toBe(
      "/login?next=%2Freports%3Ftab%3Dopen&team_id=acme",
    );
    expect(response.headers.getSetCookie()).toHaveLength(1);
    expect(response.headers.get("cache-control")).toBe("private, no-store");
  });
});

describe("AGuardCanHaveItsOwnSignInOptions", () => {
  it("replaces those of the settings", async () => {
    const { guards, decide } = hosted(401);
    const guard = guards.login({ signIn: { flowPurpose: "reauth" } });
    const response = await decide(guard, "/a");
    expect(response.headers.get("location")).toBe("/login?flow_purpose=reauth&next=%2Fa");
  });

  it("refuses wrong ones", async () => {
    const { guards, decide } = hosted(401);
    const guard = guards.login({ signIn: { flowPurpose: "other" } });
    expect((await decide(guard, "/a")).status).toBe(500);
  });
});

describe("AHostedGuardRefusesAWrite", () => {
  it("answers 401", async () => {
    const { guards, decide } = hosted(401);
    expect((await decide(guards.login(), "/a", "POST")).status).toBe(401);
  });
});

describe("ALoginPageBehindItsGuardIsAnError", () => {
  it("answers 500 instead of a loop", async () => {
    const { guards, decide } = hosted(401);
    expect((await decide(guards.login(), "/login/")).status).toBe(500);
  });
});

describe("AHostedGuardAnswers503WithoutAVerdict", () => {
  it("keeps the cookie", async () => {
    const { guards, decide } = hosted(500);
    const response = await decide(guards.login(), "/a");
    expect(response.status).toBe(503);
    expect(response.headers.getSetCookie()).toEqual([]);
  });
});

describe("SignedOutGuard", () => {
  it.each([
    ["signed in", 200, "/login", 302, "/home"],
    ["signed out", 401, "/login", 200, null],
    ["undecided", 500, "/login", 200, null],
    ["a flow", 200, "/login?flow=1", 200, null],
    ["an auth request", 200, "/login?auth_request=1", 200, null],
    ["a reauthentication", 200, "/login?flow_purpose=reauth", 200, null],
    ["another login", 200, "/login?flow_purpose=login", 302, "/home"],
    ["the target itself", 200, "/home/", 500, null],
  ])("handles %s", async (_name, status, target, want, location) => {
    const { guards, decide } = hosted(status);
    const response = await decide(guards.signedOut("/home"), target);
    expect([response.status, response.headers.get("location")]).toEqual([want, location]);
  });
});

describe("AVisitorOfTheSignedOutPageHasNoCaller", () => {
  it.each([401, 500])("passes without one after %i", async (status) => {
    const { guards, decide } = hosted(status);
    const response = await decide(guards.signedOut("/home"), "/login");
    await expect(response.text()).resolves.toBe("nobody");
  });
});

describe("ASignedOutGuardNeedsALocalTarget", () => {
  it("refuses another site", () => {
    const { guards } = hosted(200);
    expect(() => guards.signedOut("//evil.example")).toThrow("config_invalid (redirectTo)");
  });
});

const api = "https://orders.example.com" as never;

async function proofSetup() {
  const sender = new ZitadelDPoPSender(await fakeSigner());
  const claims = {
    sub: "ada",
    auth_time: 1_700_000_000,
    cnf: { jkt: await sender.thumbprint() },
  };
  const verifier = {
    verify: async (token: ZitadelAccessToken) => new ZitadelV4Dialect().principal(claims, token),
  };
  const parts = { verifier, clock: systemClock, dialect: new ZitadelV4Dialect() } as never;
  const checker = new ZitadelDPoPChecker(new ZitadelReplayGuard(new ZitadelMemoryCache()));
  const expectation = { issuer: "https://id.example.com" as never, audiences: [api] as never };
  const serve = (guard: ZitadelGuard, request: Request) =>
    wrap(guard, async () => new Response("ok"))(request);
  const signed = () =>
    sender.prove(new Request(`${api}/orders`), ZitadelAccessToken.from("at"), undefined);
  return { parts, checker, expectation, serve, signed };
}

describe("ARejectGuardChecksProofs", () => {
  const bearer = () => new Request(`${api}/orders`, { headers: { authorization: "Bearer at" } });
  type Setup = Awaited<ReturnType<typeof proofSetup>>;
  const proven = (s: Setup) =>
    new ZitadelRejectGuard(s.parts, {
      expectation: s.expectation,
      proofs: { address: api, checkers: [s.checker] },
    });
  const plain = (s: Setup) => new ZitadelRejectGuard(s.parts, { expectation: s.expectation });

  it.each<[string, typeof proven, (s: Setup) => Promise<Request> | Request, number, RegExp]>([
    ["a proven token", proven, (s) => s.signed(), 200, /^$/],
    ["a bound token as bearer", proven, bearer, 401, /^DPoP error="invalid_token"/],
    ["a bound bearer token, no proofs", plain, bearer, 401, /^Bearer error="invalid_token"/],
    ["DPoP without a checker", plain, (s) => s.signed(), 401, /^Bearer error="invalid_token"/],
    ["no token", proven, () => new Request(`${api}/orders`), 401, /^DPoP algs=/],
  ])("answers %s", async (_name, guard, request, status, says) => {
    const s = await proofSetup();
    const response = await s.serve(guard(s), await request(s));
    expect(response.status).toBe(status);
    expect(response.headers.get("www-authenticate") ?? "").toMatch(says);
  });

  it("answers 429 to a user with too many unexpired proofs", async () => {
    const s = await proofSetup();
    const guard = new ZitadelRejectGuard(s.parts, {
      expectation: s.expectation,
      proofs: {
        address: api,
        checkers: [
          new ZitadelDPoPChecker(new ZitadelReplayGuard(new ZitadelMemoryCache()), {
            maxProofsPerUser: 1,
          }),
        ],
      },
    });
    await s.serve(guard, await s.signed());
    const response = await s.serve(guard, await s.signed());
    expect(response.status).toBe(429);
    expect(response.headers.get("retry-after")).toBe("5");
    expect(response.headers.get("www-authenticate")).toBeNull();
  });

  it.each([
    ["no expectation", false, api, true],
    ["plain http", true, "http://orders.example.com" as never, true],
    ["no checker", true, api, false],
    ["a missing checker", true, api, undefined],
  ])("refuses to build with %s", async (_name, expects, address, checks) => {
    const s = await proofSetup();
    const checkers = checks === undefined ? [undefined as never] : checks ? [s.checker] : [];
    expect(
      () =>
        new ZitadelRejectGuard(s.parts, {
          ...(expects && { expectation: s.expectation }),
          proofs: { address, checkers },
        }),
    ).toThrow("config_invalid (proofs)");
  });

  it("refuses a role guard of an API to redirect", async () => {
    const s = await proofSetup();
    const guards = new ZitadelGuards({
      ...(s.parts as object),
      permissions: { canAnswer: () => true },
    } as never);
    const guard = guards.scope(ZitadelScope.from("a"), {
      expectation: s.expectation,
      proofs: { address: api, checkers: [s.checker] },
    });
    const response = await s.serve(guard, bearer());
    expect(response.status).toBe(401);
  });
});

describe("AllKeepsTheHeadersOfEveryGuard", () => {
  const adding = (name: string): ZitadelGuard => ({
    decide: async () => ({ kind: "proceed", headers: new Headers({ [name]: "1" }) }),
  });

  it("adds the headers of both guards", async () => {
    const all = new ZitadelAllGuards(adding("dpop-nonce"), adding("x-other"));
    const response = await wrap(all, async () => new Response())(new Request(url));
    expect([response.headers.get("dpop-nonce"), response.headers.get("x-other")]).toEqual([
      "1",
      "1",
    ]);
  });

  it("adds the headers of a guard that is used again once", async () => {
    const found = new ZitadelPrincipal({ kind: "user", id: "a" as never, amr: ["mfa"] });
    const first: ZitadelGuard = {
      decide: async () => ({
        kind: "proceed",
        principal: found,
        headers: new Headers({ "dpop-nonce": "n" }),
      }),
    };
    const { auth } = await setup();
    const all = new ZitadelAllGuards(first, auth.guards.stepUp({ mfa: true }, first));
    const response = await wrap(all, async () => new Response())(new Request(url));
    expect(response.headers.get("dpop-nonce")).toBe("n");
  });
});

describe("AGuardOfAnotherInstanceChecksItsOwnCaller", () => {
  // Another secret, so the cookie of this instance names nobody to the other one.
  const another = () =>
    setup({}, {}, { secrets: [ZitadelSecret.from("another-secret-".repeat(3))] });

  it("does not pass the login of another instance on the caller of this one", async () => {
    const { auth, cookie, call } = await setup();
    const other = await another();
    const all = new ZitadelAllGuards(auth.guards.login(), other.auth.guards.login());
    expect((await call(all, { cookie })).status).toBe(302);
  });

  it("does not pass the role of another instance on the caller of this one", async () => {
    const { auth, cookie, call } = await setup(session);
    const other = await another();
    const all = new ZitadelAllGuards(auth.guards.login(), other.auth.guards.role(admin));
    expect((await call(all, { cookie })).status).not.toBe(200);
  });

  it("does not reuse the caller of this instance on a reject guard of another", async () => {
    const { auth, cookie, call } = await setup();
    const other = await another();
    const all = new ZitadelAllGuards(auth.guards.reject(), other.auth.guards.reject());
    expect((await call(all, { cookie })).status).toBe(401);
  });
});

describe("AChainChecksTheCallerItReturns", () => {
  async function mixed(
    stored: Parameters<typeof fakeUser>[0] = session,
    claims: Record<string, unknown> = {},
  ) {
    const found = await setup(stored);
    const { auth, issuer } = found;
    const resource = auth.resource(ZitadelResourceUrl.from("https://app.example.com"), {
      audiences: [issuer.clientId as never],
    });
    const token = await issuer.token({
      sub: "bob",
      aud: [issuer.clientId],
      amr: ["pwd"],
      ...claims,
    });
    return { ...found, resource, authorization: `Bearer ${token}` };
  }

  it("refuses a token without the role next to the session of an admin", async () => {
    const { auth, call, cookie, resource, authorization } = await mixed();
    const all = new ZitadelAllGuards(resource.guard(), auth.guards.role(admin));
    expect((await call(all, { authorization, cookie })).status).toBe(403);
  });

  it("refuses step-up on the token caller next to a stronger session", async () => {
    const { auth, call, cookie, resource, authorization } = await mixed({ amr: ["mfa"] });
    const all = new ZitadelAllGuards(resource.guard(), auth.guards.stepUp({ mfa: true }));
    expect((await call(all, { authorization, cookie })).status).toBe(401);
  });

  it("refuses an actor token next to the session of a caller without an actor", async () => {
    const { auth, call, cookie, resource, authorization } = await mixed(session, {
      act: { sub: "eve" },
    });
    const all = new ZitadelAllGuards(resource.guard(), auth.guards.actor());
    expect((await call(all, { authorization, cookie })).status).toBe(403);
  });

  it("checks the token caller next to a weaker session", async () => {
    const { auth, call, cookie, resource, authorization } = await mixed(session, { amr: ["mfa"] });
    const all = new ZitadelAllGuards(resource.guard(), auth.guards.stepUp({ mfa: true }));
    expect(await (await call(all, { authorization, cookie })).text()).toBe("bob");
  });

  it("refuses a resource guard that finds another caller than the session", async () => {
    const { auth, call, cookie, resource, authorization } = await mixed();
    const all = new ZitadelAllGuards(auth.guards.login(), resource.guard());
    expect((await call(all, { authorization, cookie })).status).toBe(401);
  });

  it("does not pass the role of another instance on the token caller", async () => {
    const { call, resource, authorization } = await mixed();
    const other = await setup(session);
    const all = new ZitadelAllGuards(resource.guard(), other.auth.guards.role(admin));
    expect((await call(all, { authorization, cookie: other.cookie })).status).toBe(401);
  });

  it("refuses stacked guards that find different callers", async () => {
    const { auth, cookie, resource, authorization } = await mixed();
    const inner = wrap(auth.guards.role(admin), async () => new Response("ran"));
    const outer = wrap(resource.guard(), async (request) => inner(request));
    const response = await outer(new Request(url, { headers: { authorization, cookie } }));
    expect(response.status).toBe(401);
  });
});

describe("GuardOptionsThatTheGuardDoesNotUseAreRefused", () => {
  const scope = ZitadelScope.from("orders:read");
  const team = "t" as never;

  it.each<[string, string, (auth: ZitadelAuth) => unknown]>([
    [
      "signIn",
      "a login guard outside the hosted mode",
      (auth) => auth.guards.login({ signIn: {} }),
    ],
    ["team", "a login guard", (auth) => auth.guards.login({ team } as never)],
    ["team", "a reject guard", (auth) => auth.guards.reject({ team } as never)],
    ["signIn", "a reject guard", (auth) => auth.guards.reject({ signIn: {} } as never)],
    ["team", "an actor guard", (auth) => auth.guards.actor({ team } as never)],
    ["team", "a scope guard", (auth) => auth.guards.scope(scope, { team } as never)],
    ["object", "a role guard", (auth) => auth.guards.role(admin, { object: {} } as never)],
    ["signIn", "a role guard", (auth) => auth.guards.role(admin, { signIn: {} } as never)],
    [
      "problemDetails",
      "a role guard of a page",
      (auth) => auth.guards.role(admin, { problemDetails: true }),
    ],
    [
      "problemDetails",
      "a scope guard of a page",
      (auth) => auth.guards.scope(scope, { problemDetails: true }),
    ],
  ])("refuses %s on %s", async (field, _guard, build) => {
    const { auth } = await setup();
    expect(() => build(auth)).toThrow(
      expect.objectContaining({ code: "config_invalid", details: { field } }),
    );
  });

  it("keeps the options that a guard uses", async () => {
    const { auth } = await setup();
    expect(() => auth.guards.role(admin, { team, callers: ["user"] })).not.toThrow();
    expect(() => auth.guards.reject({ problemDetails: true })).not.toThrow();
  });
});

describe("ANonBrowserRequestGetsAChallengeInsteadOfALogin", () => {
  const answer = (guard: ZitadelGuard, headers: Record<string, string>, method = "GET") =>
    wrap(guard, async () => new Response("ran"))(new Request(url, { headers, method }));

  it.each([
    ["no accept", {}],
    ["json", { accept: "application/json" }],
    ["a wildcard", { accept: "*/*" }],
    ["a bearer token", { accept: "text/html", authorization: "Bearer at" }],
  ] as const)("answers 401 with a challenge to %s on the login", async (_name, headers) => {
    const { auth } = await setup();
    const response = await answer(auth.guards.login(), { ...headers });
    expect(response.status).toBe(401);
    expect(response.headers.get("www-authenticate")).toMatch(/^Bearer/);
  });

  it("answers a write to the login with a challenge", async () => {
    const { auth } = await setup();
    const response = await answer(auth.guards.login(), { accept: "text/html" }, "POST");
    expect(response.status).toBe(401);
    expect(response.headers.get("www-authenticate")).toMatch(/^Bearer/);
  });

  it("answers a signed-out caller of a role with a challenge, not a login", async () => {
    const { auth } = await setup();
    const response = await answer(auth.guards.role(admin), { accept: "application/json" });
    expect(response.status).toBe(401);
    expect(response.headers.get("www-authenticate")).toMatch(/^Bearer/);
  });

  it("answers a signed-out caller of an actor with a challenge, not a login", async () => {
    const { auth } = await setup();
    const response = await answer(auth.guards.actor(), { accept: "application/json" });
    expect(response.status).toBe(401);
    expect(response.headers.get("www-authenticate")).toMatch(/^Bearer/);
  });

  it("answers a session that needs a stronger login to a caller that is no page", async () => {
    const { auth, cookie } = await setup();
    const response = await answer(auth.guards.stepUp({ mfa: true }), {
      accept: "application/json",
      cookie,
    });
    expect(response.status).toBe(401);
    expect(response.headers.get("www-authenticate")).toBeTruthy();
  });

  it("sends a page load of a session that needs a stronger login to the login", async () => {
    const { auth, cookie } = await setup();
    const response = await answer(auth.guards.stepUp({ mfa: true }), {
      accept: "text/html",
      cookie,
    });
    expect(response.status).toBe(302);
    expect(response.headers.get("location")).toContain("/authorize?");
  });
});
