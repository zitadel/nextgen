import { ZitadelV5Dialect } from "../../src/dialect/dialect.ts";
import type { ZitadelAccessToken } from "../../src/credential/credential.ts";
import { ZitadelAuth } from "../../src/auth.ts";
import { wrap } from "../../src/guard/guard.ts";
import {
  ZitadelAudience,
  ZitadelResourceUrl,
  ZitadelRole,
  ZitadelScope,
} from "../../src/identifier/identifier.ts";
import type { ZitadelProtectedResourceOptions } from "../../src/resource/resource.ts";
import { ZitadelFakeIssuer } from "../../src/testkit/issuer.ts";
import { ZitadelAuthError } from "../../src/failure/failure.ts";

const address = "https://orders.example.com" as never;

async function setup(options: ZitadelProtectedResourceOptions = {}) {
  const issuer = await ZitadelFakeIssuer.create();
  const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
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

  it("needs a role in the own team, and a user", async () => {
    const { call, bearer } = await setup({ roles: [ZitadelRole.from("r")] });
    expect((await call(await bearer())).status).toBe(403);
    expect(
      (await call(await bearer({ sub: "s", client_id: "s", auth_time: undefined, sid: undefined })))
        .status,
    ).toBe(403);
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

  it.each(["Basic abc", "Bearer a, Bearer b"])("answers %s with 400", async (authorization) => {
    const { call } = await setup();
    expect((await call(authorization)).status).toBe(400);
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
});
