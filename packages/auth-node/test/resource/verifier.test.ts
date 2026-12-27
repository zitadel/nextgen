import { readFileSync } from "node:fs";
import { ZitadelV4Dialect } from "../../src/dialect/dialect.ts";
import { ZitadelAccessToken } from "../../src/credential/credential.ts";
import { ZitadelKeySet } from "../../src/jose/keyset.ts";
import { createServices } from "../../src/port/port.ts";
import { ZitadelLocalVerifier, ZitadelRemoteVerifier } from "../../src/resource/verifier.ts";
import { ZitadelAuth } from "../../src/auth.ts";
import { wrap } from "../../src/guard/guard.ts";
import { ZitadelAudience } from "../../src/identifier/identifier.ts";
import type { ZitadelProtectedResourceOptions } from "../../src/resource/resource.ts";
import { ZitadelFakeIssuer } from "../../src/testkit/issuer.ts";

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

const vectors = <T>(name: string): T =>
  JSON.parse(
    readFileSync(new URL(`../../../auth-testdata/vectors/${name}.json`, import.meta.url), "utf8"),
  ) as T;

const file = vectors<{
  issuer: string;
  audience: string;
  now: number;
  jwks: unknown;
  cases: { name: string; token: string; error: string | null }[];
}>("jwt");

describe("IntrospectionNeedsExpiryIssuerAndStart", () => {
  it.each([
    ["without exp", { exp: undefined }],
    ["that is not valid yet", { nbf: 4_000_000_000 }],
  ])("refuses a token %s", async (_name, claims) => {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
    const audience = ZitadelAudience.from(issuer.clientId);
    issuer.answers.set("/introspect", () =>
      Response.json({
        active: true,
        iss: issuer.issuer,
        aud: issuer.clientId,
        sub: "u",
        exp: Math.floor(issuer.clock.now().getTime() / 1000) + 600,
        ...claims,
      }),
    );
    await expect(
      new ZitadelRemoteVerifier(auth.tokenClient).verify(ZitadelAccessToken.from("opaque"), {
        issuer: issuer.issuer as never,
        audiences: [audience],
      }),
    ).rejects.toMatchObject({ code: "token_invalid" });
  });

  it("refuses a refresh token that introspection calls active", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
    issuer.answers.set("/introspect", () =>
      Response.json({
        active: true,
        token_type: "refresh_token",
        iss: issuer.issuer,
        aud: issuer.clientId,
        sub: "u",
        exp: Math.floor(issuer.clock.now().getTime() / 1000) + 600,
      }),
    );
    await expect(
      new ZitadelRemoteVerifier(auth.tokenClient).verify(ZitadelAccessToken.from("opaque"), {
        issuer: issuer.issuer as never,
        audiences: [ZitadelAudience.from(issuer.clientId)],
      }),
    ).rejects.toMatchObject({ code: "token_invalid" });
  });

  it("refuses a token without an issuer", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
    issuer.answers.set("/introspect", () =>
      Response.json({
        active: true,
        aud: issuer.clientId,
        sub: "u",
        exp: Math.floor(issuer.clock.now().getTime() / 1000) + 600,
      }),
    );
    await expect(
      new ZitadelRemoteVerifier(auth.tokenClient).verify(ZitadelAccessToken.from("opaque"), {
        issuer: issuer.issuer as never,
        audiences: [ZitadelAudience.from(issuer.clientId)],
      }),
    ).rejects.toMatchObject({ code: "token_invalid" });
  });
});

describe("IntrospectionRefusesInactive", () => {
  it("keeps a positive answer for the given time", async () => {
    const { issuer, auth } = await setup();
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

describe("JWTVectors", () => {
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
