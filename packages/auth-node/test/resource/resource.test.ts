import { ZitadelV5Dialect } from "../../src/dialect/dialect.ts";
import { ZitadelAccessToken, ZitadelSealer } from "../../src/credential/credential.ts";
import { ZitadelAuth } from "../../src/auth.ts";
import { wrap } from "../../src/guard/guard.ts";
import { ZitadelAllGuards } from "../../src/guard/guards.ts";
import {
  ZitadelAudience,
  ZitadelIssuer,
  ZitadelResourceUrl,
  ZitadelRole,
  ZitadelScope,
} from "../../src/identifier/identifier.ts";
import type { ZitadelProtectedResourceOptions } from "../../src/resource/resource.ts";
import { ZitadelFakeIssuer } from "../../src/testkit/issuer.ts";
import { ZitadelAuthError } from "../../src/failure/failure.ts";
import { ZitadelMemoryCache } from "../../src/port/port.ts";
import { ZitadelDPoPChecker, ZitadelDPoPSender } from "../../src/proof/dpop.ts";
import { ZitadelReplayGuard } from "../../src/proof/replay.ts";
import {
  ZitadelHttpSignatureChecker,
  ZitadelHttpSignatureSender,
} from "../../src/proof/signature.ts";
import { fakeSigner, testSecret } from "../../src/testkit/fakes.ts";
import { ZitadelSecret } from "../../src/credential/credential.ts";
import type {
  ZitadelAnswer,
  ZitadelDecider,
  ZitadelQuestion,
  ZitadelSubject,
} from "../../src/permission/permission.ts";

const address = "https://orders.example.com" as never;

async function setup(options: ZitadelProtectedResourceOptions = {}, decider?: ZitadelDecider) {
  const issuer = await ZitadelFakeIssuer.create();
  const auth = new ZitadelAuth(issuer.config(), {
    fetch: issuer.fetch,
    clock: issuer.clock,
    ...(decider === undefined ? {} : { decider }),
  });
  const resource = auth.resource(address, {
    audiences: [ZitadelAudience.from(issuer.clientId)],
    ...options,
  });
  const handler = wrap(
    resource.guard(),
    async (_request, { principal }) => new Response(principal?.id),
  );
  const call = (authorization?: string, url = "https://orders.example.com/") =>
    handler(new Request(url, { headers: authorization === undefined ? {} : { authorization } }));
  const bearer = async (claims = {}, header?: Record<string, unknown>) =>
    `Bearer ${await issuer.token(claims, header)}`;
  return { issuer, auth, resource, call, bearer };
}

const bound = { cnf: { jkt: "x" } };

const passes = () => Promise.resolve(new Headers());

describe("ABoundTokenNeedsACheckOfItsKey", () => {
  it.each([
    ["a checker that does not bind keys", { check: passes }, 401],
    ["a checker that binds keys", { check: passes, bindsKey: true }, 200],
  ])("answers a bound token with %s", async (_name, proof, status) => {
    const { call, bearer } = await setup({ proofs: [proof] });
    expect((await call(await bearer(bound))).status).toBe(status);
  });

  it("needs every checker that binds to agree", async () => {
    const passes = () => Promise.resolve(new Headers());
    const refuses = async () => {
      throw new ZitadelAuthError("proof_invalid", {});
    };
    const ignores = { check: passes };
    const binding = { check: refuses, bindsKey: true };
    for (const proofs of [
      [ignores, binding],
      [binding, ignores],
    ]) {
      const { call, bearer } = await setup({ proofs });
      expect((await call(await bearer({ cnf: { jkt: "x" } }))).status).toBe(401);
    }
  });
});

describe("ARoleNeedsAnActiveTeam", () => {
  it("refuses a role of a caller without an active team", async () => {
    const verifier = {
      verify: (token: ZitadelAccessToken) =>
        Promise.resolve(
          new ZitadelV5Dialect().principal({ sub: "u", sid: "s", roles: ["admin"] }, token),
        ),
    };
    const { call } = await setup({ verifier, roles: [ZitadelRole.from("admin")] });
    expect((await call("Bearer t")).status).toBe(403);
  });

  it("needs every role of the list in the active team", async () => {
    const holding = (roles: Record<string, string[]>) => ({
      verify: (token: ZitadelAccessToken) =>
        Promise.resolve(
          new ZitadelV5Dialect().principal(
            {
              sub: "u",
              sid: "s",
              team_id: "t",
              roles: Object.entries(roles)
                .filter(([, teams]) => teams.includes("t"))
                .map(([role]) => role),
            },
            token,
          ),
        ),
    });
    const required = [ZitadelRole.from("admin"), ZitadelRole.from("editor")];
    const onlyAdmin = await setup({ verifier: holding({ admin: ["t"] }), roles: required });
    expect((await onlyAdmin.call("Bearer t")).status).toBe(403);
    const split = await setup({
      verifier: holding({ admin: ["t"], editor: ["other"] }),
      roles: required,
    });
    expect((await split.call("Bearer t")).status).toBe(403);
    const both = await setup({
      verifier: holding({ admin: ["t"], editor: ["t"] }),
      roles: required,
    });
    expect((await both.call("Bearer t")).status).toBe(200);
  });

  it("needs a role in the own team, and a user", async () => {
    const { call, bearer } = await setup({ roles: [ZitadelRole.from("r")] });
    expect((await call(await bearer())).status).toBe(403);
    expect(
      (await call(await bearer({ sub: "s", client_id: "s", auth_time: undefined, sid: undefined })))
        .status,
    ).toBe(403);
  });
});

describe("AResourceNeedsNoClientId", () => {
  it("accepts a token without a client ID, and refuses a login", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(
      { issuer: issuer.config().issuer },
      { fetch: issuer.fetch, clock: issuer.clock },
    );
    const handler = wrap(
      auth.resource(address, { audiences: [ZitadelAudience.from(issuer.clientId)] }).guard(),
      async () => new Response("ok"),
    );
    const token = await issuer.token();
    const request = new Request("https://orders.example.com/", {
      headers: { authorization: `Bearer ${token}` },
    });
    expect((await handler(request)).status).toBe(200);
    expect(() => auth.logout).toThrow("config_invalid (clientId)");
  });
});

describe("DocumentAndConfiguration", () => {
  it("publishes its metadata", async () => {
    const { resource } = await setup({ scopes: [ZitadelScope.from("a")] });
    await expect(resource.document.toResponse().json()).resolves.toMatchObject({
      resource: address,
      scopes_supported: ["a"],
    });
  });

  it("takes a token for the portless form of an address with the default port", async () => {
    const { auth, bearer } = await setup();
    const resource = auth.resource(ZitadelResourceUrl.from("https://orders.example.com:443"));
    const handler = wrap(resource.guard(), async () => new Response("in"));
    const authorization = await bearer({ aud: "https://orders.example.com" });
    const response = await handler(new Request(address, { headers: { authorization } }));
    expect(response.status).toBe(200);
  });

  it("refuses an address that is no resource", async () => {
    for (const bad of ["http://orders.example.com", "nonsense", `${address}?a=1`]) {
      expect(() => ZitadelResourceUrl.from(bad), bad).toThrow("config_invalid");
    }
  });
});

describe("EveryChallengeNamesTheScopes", () => {
  it.each([undefined, { aud: "x" }])("names the scopes in the 401 of %j", async (claims) => {
    const { call, bearer } = await setup({ scopes: [ZitadelScope.from("orders:read")] });
    const response = await call(claims && (await bearer(claims)));
    expect(response.headers.get("www-authenticate")).toContain('scope="orders:read"');
  });
});

describe("ExpiredAndBoundAndForgedTokens", () => {
  it.each([
    ["another audience", { aud: "x" }, undefined],
    ["an expired token", { exp: 1 }, undefined],
    ["an ID token", {}, { typ: "JWT" }],
    ["a bound token without a checker", { cnf: { jkt: "x" } }, undefined],
  ])("refuses %s with invalid_token", async (_name, claims, header) => {
    const { call, bearer } = await setup();
    const response = await call(await bearer(claims, header));
    expect(response.status).toBe(401);
    expect(response.headers.get("www-authenticate")).toContain('error="invalid_token"');
  });

  it.each([
    [{ jti: "1", sid: undefined, auth_time: undefined }, 200],
    [{ jti: "1" }, 401],
    [{ sid: undefined }, 401],
  ])("accepts the JWT access token of ZITADEL v4 by its claims %j", async (claims, status) => {
    const { call, bearer } = await setup({ callers: ["user", "service"] });
    expect((await call(await bearer(claims, { typ: "JWT" }))).status).toBe(status);
  });

  it("does not take a v4 JWT without a login trace for a user", async () => {
    const { call, bearer } = await setup();
    const token = await bearer({ jti: "1", sid: undefined, auth_time: undefined }, { typ: "JWT" });
    expect((await call(token)).status).toBe(403);
  });

  it("does not take a service token with its own user ID for a user", async () => {
    const { call, bearer } = await setup();
    const token = await bearer({
      sub: "123",
      client_id: "robot",
      sid: undefined,
      auth_time: undefined,
    });
    expect((await call(token)).status).toBe(403);
  });

  it("runs every proof checker", async () => {
    const check = vi.fn(async () => new Headers());
    const { call, bearer } = await setup({ proofs: [{ check }] });
    await call(await bearer());
    expect(check).toHaveBeenCalledOnce();
  });
});

describe("Guard", () => {
  it("accepts a signed token", async () => {
    const { call, bearer } = await setup();
    await expect((await call(await bearer())).text()).resolves.toBe("user-1");
  });

  it("challenges a request without a token", async () => {
    const { call } = await setup();
    const response = await call();
    expect(response.status).toBe(401);
    expect(response.headers.get("www-authenticate")).toBe(
      'Bearer resource_metadata="https://orders.example.com/.well-known/oauth-protected-resource"',
    );
  });

  it.each(["Bearer a, Bearer b", "Bearer a b", "DPoP"])(
    "answers %s with 400",
    async (authorization) => {
      const { call } = await setup();
      expect((await call(authorization)).status).toBe(400);
    },
  );

  it("takes another scheme for no token", async () => {
    const { call } = await setup();
    const response = await call("Basic abc");
    expect(response.status).toBe(401);
    expect(response.headers.get("www-authenticate")).not.toContain("error");
  });

  it("refuses a token in the query", async () => {
    const { call, bearer } = await setup();
    expect((await call(await bearer(), "https://orders.example.com/?access_token=x")).status).toBe(
      400,
    );
  });

  it("asks for a missing scope", async () => {
    const { call, bearer } = await setup({ scopes: [ZitadelScope.from("orders:read")] });
    const response = await call(await bearer());
    expect(response.status).toBe(403);
    expect(response.headers.get("www-authenticate")).toContain(
      'error="insufficient_scope", scope="orders:read"',
    );
    expect((await call(await bearer({ scope: "orders:read" }))).status).toBe(200);
  });

  it("asks the server about an opaque token", async () => {
    const { call, issuer } = await setup();
    issuer.answers.set("/introspect", () =>
      Response.json({
        active: true,
        iss: issuer.issuer,
        aud: [issuer.clientId],
        sub: "u",
        amr: ["pwd"],
        exp: Math.floor(issuer.clock.now().getTime() / 1000) + 600,
      }),
    );
    expect((await call("Bearer opaque")).status).toBe(200);
    expect(issuer.requests.at(-1)?.url.pathname).toBe("/introspect");
  });

  it("checks a proof once when All uses the guard twice", async () => {
    const check = vi.fn(passes);
    const { resource, auth, bearer } = await setup({ proofs: [{ check, bindsKey: true }] });
    const all = new ZitadelAllGuards(resource.guard(), auth.guards.stepUp({}, resource.guard()));
    const headers = { authorization: await bearer(bound) };
    await all.decide(new Request(address, { headers }));
    expect(check).toHaveBeenCalledTimes(1);
  });
});

const checkerOf = (
  issuer: ZitadelFakeIssuer,
  options: Omit<ConstructorParameters<typeof ZitadelDPoPChecker>[1], "clock"> = {},
) =>
  new ZitadelDPoPChecker(new ZitadelReplayGuard(new ZitadelMemoryCache({ clock: issuer.clock })), {
    clock: issuer.clock,
    ...options,
  });

// An API with a DPoP checker, and a client with its key and bound token.
async function dpopApp(
  options: Omit<ConstructorParameters<typeof ZitadelDPoPChecker>[1], "clock"> = {},
  more: ZitadelProtectedResourceOptions = {},
  checks = true,
) {
  const issuer = await ZitadelFakeIssuer.create();
  const checker = checkerOf(issuer, options);
  const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
  const resource = auth.resource(address, {
    audiences: [ZitadelAudience.from(issuer.clientId)],
    ...(checks && { proofs: [checker] }),
    ...more,
  });
  const handler = wrap(resource.guard(), async () => new Response("ok"));
  const sender = new ZitadelDPoPSender(await fakeSigner(), { clock: issuer.clock });
  const token = await issuer.token({ cnf: { jkt: await sender.thumbprint() } });
  const unbound = await issuer.token();
  // What the server sees: an internal address, and a proof for the given one.
  const send = async (
    scheme: string,
    value: string,
    signedFor?: string,
    nonce?: string,
  ): Promise<Response> => {
    const headers = new Headers(scheme ? { authorization: `${scheme} ${value}` } : {});
    if (signedFor !== undefined) {
      const proven = await sender.prove(
        new Request(signedFor),
        ZitadelAccessToken.from(value),
        nonce,
      );
      headers.set("dpop", proven.headers.get("dpop") as string);
    }
    return handler(new Request("http://10.0.0.1:8080/orders", { headers }));
  };
  return { issuer, resource, sender, token, unbound, send };
}

const orders = "https://orders.example.com/orders";

describe("DPoP", () => {
  type App = Awaited<ReturnType<typeof dpopApp>>;
  const strict = {};
  const mixed = { allowBearer: true };

  it.each<[string, object, (app: App) => Promise<Response>, number, string[]]>([
    ["a proven token", strict, (a) => a.send("DPoP", a.token, orders), 200, []],
    [
      "the htu of another host",
      strict,
      (a) => a.send("DPoP", a.token, "https://evil.example.com/orders"),
      401,
      ['DPoP error="invalid_dpop_proof"'],
    ],
    ["no proof", strict, (a) => a.send("DPoP", a.token), 401, ['DPoP error="invalid_dpop_proof"']],
    [
      "no token",
      strict,
      (a) => a.send("", ""),
      401,
      ["DPoP resource_metadata=", 'algs="RS256 PS256 ES256 ES384 EdDSA"'],
    ],
    [
      "a stolen token as bearer",
      strict,
      (a) => a.send("Bearer", a.token),
      401,
      ['DPoP error="invalid_token"'],
    ],
    [
      "a stolen token, bearer allowed",
      mixed,
      (a) => a.send("Bearer", a.token),
      401,
      ['Bearer error="invalid_token"'],
    ],
    [
      "a bound bearer token with proof",
      mixed,
      (a) => a.send("Bearer", a.token, orders),
      401,
      ['Bearer error="invalid_token"'],
    ],
    [
      "an unbound token",
      strict,
      (a) => a.send("Bearer", a.unbound),
      401,
      ['DPoP error="invalid_token"'],
    ],
    ["an unbound token, bearer allowed", mixed, (a) => a.send("Bearer", a.unbound), 200, []],
    [
      "an unbound token as DPoP",
      mixed,
      (a) => a.send("DPoP", a.unbound, orders),
      401,
      ['DPoP error="invalid_token"', "Bearer resource_metadata"],
    ],
    [
      "no token, bearer allowed",
      mixed,
      (a) => a.send("", ""),
      401,
      ["Bearer resource_metadata", "DPoP resource_metadata"],
    ],
  ])("answers %s", async (_name, options, send, status, says) => {
    const response = await send(await dpopApp(options));
    expect(response.status).toBe(status);
    for (const text of says) {
      expect(response.headers.get("www-authenticate")).toContain(text);
    }
  });

  it.each(["token", "unbound"] as const)(
    "refuses the DPoP scheme with the %s on an API without a checker",
    async (which) => {
      const app = await dpopApp({}, {}, false);
      const response = await app.send("DPoP", app[which], orders);
      expect(response.status).toBe(401);
      expect(response.headers.get("www-authenticate")).toMatch(/^Bearer error="invalid_token"/);
    },
  );

  it("names a missing scope", async () => {
    const app = await dpopApp({}, { scopes: [ZitadelScope.from("x")] });
    const response = await app.send("DPoP", app.token, orders);
    expect(response.status).toBe(403);
    expect(response.headers.get("www-authenticate")).toContain(
      'DPoP error="insufficient_scope", scope="x"',
    );
  });

  it("answers 429 to a user with too many unexpired proofs", async () => {
    const app = await dpopApp({ maxProofsPerUser: 1 });
    await app.send("DPoP", app.token, orders);
    const response = await app.send("DPoP", app.token, orders);
    expect(response.status).toBe(429);
    expect(response.headers.get("retry-after")).toBe("5");
    expect(response.headers.get("www-authenticate")).toBeNull();
  });

  it("answers 503 when the check cannot be done", async () => {
    const cache = new ZitadelMemoryCache();
    cache.addWithinLimit = () => Promise.reject(new Error("down"));
    const down = new ZitadelDPoPChecker(new ZitadelReplayGuard(cache));
    const app = await dpopApp({}, { proofs: [down] }, false);
    const sender = new ZitadelDPoPSender(await fakeSigner());
    const token = await app.issuer.token({ cnf: { jkt: await sender.thumbprint() } });
    const request = await sender.prove(
      new Request(orders),
      ZitadelAccessToken.from(token),
      undefined,
    );
    const response = await wrap(app.resource.guard(), async () => new Response())(request);
    expect(response.status).toBe(503);
    expect(response.headers.get("www-authenticate")).toBeNull();
  });
});

describe("ADPoPNonceReachesTheClient", () => {
  it("asks for a nonce, takes it and sends the next one", async () => {
    const nonce = new ZitadelSealer([ZitadelSecret.from(testSecret)]);
    const app = await dpopApp({ nonce });
    const first = await app.send("DPoP", app.token, orders);
    expect(first.status).toBe(401);
    expect(first.headers.get("www-authenticate")).toContain('error="use_dpop_nonce"');
    const asked = first.headers.get("dpop-nonce") as string;
    expect((await app.send("DPoP", app.token, orders, asked)).status).toBe(200);
    app.issuer.clock.advance(180);
    const old = await app.send("DPoP", app.token, orders, asked);
    expect(old.status).toBe(200);
    expect(old.headers.get("dpop-nonce")).not.toBeNull();
  });
});

describe("TheDocumentOfADPoPAPI", () => {
  const algorithms = ["RS256", "PS256", "ES256", "ES384", "EdDSA"];

  it.each([
    ["a bearer API", {}, false, undefined, undefined],
    ["a DPoP API", {}, true, algorithms, true],
    ["an API with both", { allowBearer: true }, true, algorithms, undefined],
  ])("describes %s", async (_name, options, checks, supported, required) => {
    const { resource } = await dpopApp(options, {}, checks);
    const document = resource.document.toJSON();
    expect(document.dpop_signing_alg_values_supported).toEqual(supported);
    expect(document.dpop_bound_access_tokens_required).toBe(required);
  });
});

describe("ABodyStaysReadableAfterACheck", () => {
  it("leaves the signed body to the handler behind a public address", async () => {
    const signer = await fakeSigner();
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
    const resource = auth.resource(address, {
      audiences: [ZitadelAudience.from(issuer.clientId)],
      proofs: [new ZitadelHttpSignatureChecker([signer.publicKey()], { clock: issuer.clock })],
    });
    const handler = wrap(resource.guard(), async (request) => new Response(await request.text()));
    const signed = await new ZitadelHttpSignatureSender(signer, { clock: issuer.clock }).prove(
      new Request(orders, { method: "POST", body: "order" }),
      ZitadelAccessToken.from(await issuer.token()),
      undefined,
    );
    // The signature covers the public address, the server sees its own.
    const seen = new Request("http://10.0.0.1:8080/orders", {
      method: "POST",
      headers: signed.headers,
      body: "order",
    });
    const response = await handler(seen);
    expect(response.status).toBe(200);
    await expect(response.text()).resolves.toBe("order");
  });
});

describe("ACustomListOfAudiencesReplacesTheAddress", () => {
  it.each([
    ["the address when a list is set", ["client"], address, 401],
    ["a listed audience", ["client"], "client", 200],
    ["the address when no list is set", undefined, address, 200],
    ["the address when the list is empty", [], address, 200],
  ])("answers %s", async (_name, listed, audience, status) => {
    const { call, bearer } = await setup({
      audiences: listed?.map((one) => ZitadelAudience.from(one)),
    });
    expect((await call(await bearer({ aud: audience }))).status).toBe(status);
  });
});

describe("a resource of another issuer", () => {
  it("reads the keys of that issuer and asks no other", async () => {
    const named = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(
      named.config({ issuer: ZitadelIssuer.from("https://app.example.net") }),
      { fetch: named.fetch, clock: named.clock },
    );
    const resource = auth.resource(address, { issuer: ZitadelIssuer.from(named.issuer) });
    const handler = wrap(resource.guard(), async () => new Response("ok"));
    const send = async (token: string) =>
      (await handler(new Request(address, { headers: { authorization: `Bearer ${token}` } })))
        .status;
    expect(await send(await named.token({ aud: [address] }))).toBe(200);
    expect(await send("opaque-token")).toBe(401);
    expect(new Set(named.requests.map(({ url }) => url.origin))).toEqual(new Set([named.issuer]));
  });
});

/**
 * A custom decider that answers each kind it names with one outcome, or fails.
 */
class Decides implements ZitadelDecider {
  readonly answers: readonly ZitadelSubject["kind"][];
  readonly #outcome: boolean | Error;

  constructor(answers: readonly ZitadelSubject["kind"][], outcome: boolean | Error) {
    this.answers = answers;
    this.#outcome = outcome;
  }

  async decide(questions: readonly ZitadelQuestion[]): Promise<readonly ZitadelAnswer[]> {
    if (this.#outcome instanceof Error) {
      throw this.#outcome;
    }
    return questions.map(() => ({ allowed: this.#outcome === true }));
  }
}

const holder = {
  "urn:zitadel:iam:org:project:roles": { admin: { t: "x" } },
  "urn:zitadel:iam:user:resourceowner:id": "t",
  roles: ["admin"],
  team_id: "t",
};

describe("ACustomDeciderAnswersRolesAndScopesOfTheResource", () => {
  it.each([
    ["refuses", false, 403],
    ["allows", true, 200],
  ])("%s an API role when the custom decider says so", async (_name, outcome, status) => {
    const { call, bearer } = await setup(
      { roles: [ZitadelRole.from("admin")] },
      new Decides(["role"], outcome),
    );
    expect((await call(await bearer(holder))).status).toBe(status);
  });

  it.each([
    ["refuses", false, 403],
    ["allows", true, 200],
  ])("%s an API scope when the custom decider says so", async (_name, outcome, status) => {
    const { call, bearer } = await setup(
      { scopes: [ZitadelScope.from("orders:read")] },
      new Decides(["scope"], outcome),
    );
    expect((await call(await bearer({ scope: "orders:read" }))).status).toBe(status);
  });

  it("names the insufficient scope when the custom decider refuses a scope", async () => {
    const { call, bearer } = await setup(
      { scopes: [ZitadelScope.from("orders:read")] },
      new Decides(["scope"], false),
    );
    const response = await call(await bearer({ scope: "orders:read" }));
    expect(response.headers.get("www-authenticate")).toContain('error="insufficient_scope"');
  });

  it("keeps the built-in role check when the custom decider answers only scopes", async () => {
    const { call, bearer } = await setup(
      { roles: [ZitadelRole.from("admin")] },
      new Decides(["scope"], false),
    );
    expect((await call(await bearer(holder))).status).toBe(200);
  });

  it("keeps the built-in scope check when the custom decider answers only roles", async () => {
    const { call, bearer } = await setup(
      { scopes: [ZitadelScope.from("orders:read")] },
      new Decides(["role"], false),
    );
    expect((await call(await bearer({ scope: "orders:read" }))).status).toBe(200);
  });

  it("answers a temporary failure of the custom decider with 503 and a retry", async () => {
    const failure = new ZitadelAuthError("server_unavailable", {});
    const { call, bearer } = await setup(
      { roles: [ZitadelRole.from("admin")] },
      new Decides(["role"], failure),
    );
    const response = await call(await bearer(holder));
    expect(response.status).toBe(503);
    expect(response.headers.get("retry-after")).toBe("5");
  });

  it("denies when the custom decider fails in a way that is not temporary", async () => {
    const { call, bearer } = await setup(
      { roles: [ZitadelRole.from("admin")] },
      new Decides(["role"], new Error("boom")),
    );
    expect((await call(await bearer(holder))).status).toBe(403);
  });

  it("keeps a token without a team without roles, even when the custom decider allows", async () => {
    const { call, bearer } = await setup(
      { roles: [ZitadelRole.from("admin")] },
      new Decides(["role"], true),
    );
    expect(
      (await call(await bearer({ "urn:zitadel:iam:org:project:roles": { admin: { t: "x" } } })))
        .status,
    ).toBe(403);
  });
});
