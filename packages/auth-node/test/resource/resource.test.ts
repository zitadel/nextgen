import { readFileSync } from "node:fs";
import { ZitadelV4Dialect } from "../../src/dialect/dialect.ts";
import { ZitadelAccessToken } from "../../src/credential/credential.ts";
import { ZitadelKeySet } from "../../src/jose/jose.ts";
import { createServices } from "../../src/port/port.ts";
import { ZitadelLocalVerifier } from "../../src/resource/resource.ts";
import { ZitadelAuth } from "../../src/auth.ts";
import { wrap } from "../../src/guard/guard.ts";
import { ZitadelAudience, ZitadelRole, ZitadelScope } from "../../src/identifier/identifiers.ts";
import {
  ZitadelRemoteVerifier,
  type ZitadelProtectedResourceOptions,
} from "../../src/resource/resource.ts";
import { ZitadelFakeIssuer } from "../../src/testkit/testkit.ts";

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

describe("ZitadelProtectedResource", () => {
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

  it("asks for a missing scope", async () => {
    const { call, bearer } = await setup({ scopes: [ZitadelScope.from("orders:read")] });
    const response = await call(await bearer());
    expect(response.status).toBe(403);
    expect(response.headers.get("www-authenticate")).toContain(
      'error="insufficient_scope", scope="orders:read"',
    );
    expect((await call(await bearer({ scope: "orders:read" }))).status).toBe(200);
  });

  it("needs a role in the own team, and a user", async () => {
    const { call, bearer } = await setup({ roles: [ZitadelRole.from("r")] });
    expect((await call(await bearer())).status).toBe(403);
    expect(
      (await call(await bearer({ sub: "s", client_id: "s", auth_time: undefined, sid: undefined })))
        .status,
    ).toBe(403);
  });

  it("runs every proof checker", async () => {
    const check = vi.fn(async () => new Headers());
    const { call, bearer } = await setup({ proofs: [{ check }] });
    await call(await bearer());
    expect(check).toHaveBeenCalledOnce();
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
      }),
    );
    expect((await call("Bearer opaque")).status).toBe(200);
    expect(issuer.requests.at(-1)?.url.pathname).toBe("/introspect");
  });

  it("publishes its metadata", async () => {
    const { resource } = await setup({ scopes: [ZitadelScope.from("a")] });
    await expect(resource.document.toResponse().json()).resolves.toMatchObject({
      resource: address,
      scopes_supported: ["a"],
    });
  });
});

describe("ZitadelRemoteVerifier", () => {
  it("keeps a positive answer for the given time", async () => {
    const { issuer, auth } = await setup();
    issuer.answers.set("/introspect", () =>
      Response.json({
        active: true,
        iss: issuer.issuer,
        aud: [issuer.clientId],
        sub: "u",
        amr: ["pwd"],
      }),
    );
    const verifier = new ZitadelRemoteVerifier(auth.tokenClient, { cacheForSeconds: 30 });
    const want = {
      issuer: issuer.issuer as never,
      audiences: [issuer.clientId as never] as [never],
    };
    const token = { reveal: () => "opaque" } as never;
    await verifier.verify(token, want);
    await verifier.verify(token, want);
    expect(issuer.requests.filter((one) => one.url.pathname === "/introspect")).toHaveLength(1);
  });

  it("refuses an inactive token", async () => {
    const { issuer, auth } = await setup();
    issuer.answers.set("/introspect", () => Response.json({ active: false }));
    const want = { issuer: issuer.issuer as never, audiences: ["a" as never] as [never] };
    await expect(
      auth.tokenVerifier.verify({ reveal: () => "o" } as never, want),
    ).rejects.toMatchObject({
      code: "token_invalid",
    });
  });
});

const vectors = <T>(name: string): T =>
  JSON.parse(
    readFileSync(new URL(`../../../auth-testdata/vectors/${name}.json`, import.meta.url), "utf8"),
  ) as T;

describe("the shared token vectors", () => {
  const file = vectors<{
    issuer: string;
    audience: string;
    now: number;
    jwks: unknown;
    cases: { name: string; token: string; error: string | null }[];
  }>("jwt");

  it.each(file.cases)("$name", async ({ token, error }) => {
    const clock = { now: () => new Date(file.now * 1000) };
    const services = createServices({ clock, fetch: async () => Response.json(file.jwks) });
    const set = new ZitadelKeySet(`${file.issuer}/keys`, services);
    const verifier = new ZitadelLocalVerifier({
      keys: async () => set,
      dialect: new ZitadelV4Dialect(),
      clock,
    });
    const code = await verifier
      .verify(ZitadelAccessToken.from(token), {
        issuer: file.issuer as never,
        audiences: [file.audience as never],
      })
      .then(
        () => null,
        (cause: { code: string }) => cause.code,
      );
    expect(code).toBe(error);
  });
});
