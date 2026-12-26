import { readFileSync } from "node:fs";
import {
  ZitadelPublicCredential,
  ZitadelSealer,
  ZitadelSecret,
} from "../../src/credential/credential.ts";
import {
  fromWireTokens,
  toWireTokens,
  ZitadelAssertionGrant,
  ZitadelCodeGrant,
  ZitadelRefreshGrant,
  ZitadelServiceGrant,
  ZitadelRevocation,
  ZitadelTokenClient,
  ZitadelTokenRenewer,
} from "../../src/grant/grant.ts";
import { parseServerMetadata } from "../../src/metadata/metadata.ts";
import { createServices } from "../../src/port/port.ts";
import { fakeSigner, ZitadelFakeIssuer } from "../../src/testkit/testkit.ts";

async function setup() {
  const issuer = await ZitadelFakeIssuer.create();
  const services = createServices({ fetch: issuer.fetch, clock: issuer.clock });
  const metadata = parseServerMetadata(
    {
      issuer: issuer.issuer,
      token_endpoint: `${issuer.issuer}/token`,
      introspection_endpoint: `${issuer.issuer}/introspect`,
      revocation_endpoint: `${issuer.issuer}/revoke`,
    },
    issuer.issuer,
  );
  const client = new ZitadelTokenClient({
    metadata: async () => metadata,
    credential: new ZitadelPublicCredential("c" as never),
    services,
  });
  const sealer = new ZitadelSealer([ZitadelSecret.from("a".repeat(32))]);
  const renewer = new ZitadelTokenRenewer(client, sealer, services);
  const set = await client.request(new ZitadelServiceGrant());
  issuer.requests.length = 0;
  return { issuer, client, renewer, set, sealer, services };
}

const text = async (grant: { parameters(): Promise<URLSearchParams> }) =>
  (await grant.parameters()).toString();

describe("grants", () => {
  it("write their parameters", async () => {
    expect(await text(new ZitadelCodeGrant({ code: "c", verifier: "v", redirectUrl: "r" }))).toBe(
      "grant_type=authorization_code&code=c&code_verifier=v&redirect_uri=r",
    );
    expect(await text(new ZitadelServiceGrant({ resources: ["https://a" as never] }))).toBe(
      "grant_type=client_credentials&resource=https%3A%2F%2Fa",
    );
    const assertion = new ZitadelAssertionGrant({
      signer: await fakeSigner(),
      subject: "s",
      audience: "a",
    });
    expect(await text(assertion)).toContain("jwt-bearer&assertion=ey");
  });

  it("round trip the sealed form", async () => {
    const { set } = await setup();
    expect(toWireTokens(fromWireTokens(toWireTokens(set)))).toEqual(toWireTokens(set));
  });
});

describe("ZitadelTokenClient", () => {
  it("returns a token set with its expiry", async () => {
    const { issuer, set } = await setup();
    expect(set.expiresAt).toEqual(new Date(issuer.clock.now().getTime() + 300_000));
    expect(set.refreshToken?.reveal()).toBe("refresh-1");
  });

  it.each([
    [400, { error: "invalid_client", error_description: "secret" }, "server_refused"],
    [500, {}, "server_unavailable"],
    [200, {}, "server_refused"],
  ])("maps the answer %s", async (status, body, code) => {
    const { issuer, client } = await setup();
    issuer.answers.set("/token", () => Response.json(body, { status }));
    await expect(client.request(new ZitadelServiceGrant())).rejects.toMatchObject({ code });
  });

  it("introspects and revokes with the right hint", async () => {
    const { issuer, client, set } = await setup();
    await expect(client.introspect(set.accessToken)).resolves.toMatchObject({ active: true });
    await client.revoke(set.refreshToken as never);
    expect(issuer.requests.at(-1)?.body.get("token_type_hint")).toBe("refresh_token");
  });
});

describe("ZitadelRevocation", () => {
  it("revokes through the client", async () => {
    const { issuer, client, set } = await setup();
    await new ZitadelRevocation(client).revoke(set.accessToken);
    expect(issuer.requests.at(-1)?.body.get("token_type_hint")).toBe("access_token");
  });
});

describe("ZitadelTokenRenewer", () => {
  it("renews once for parallel calls and keeps the result for late ones", async () => {
    const { issuer, renewer, set } = await setup();
    const [a, b] = await Promise.all([renewer.renew(set), renewer.renew(set)]);
    const late = await renewer.renew(set);
    expect(issuer.requests).toHaveLength(1);
    expect(b.accessToken.reveal()).toBe(a.accessToken.reveal());
    expect(late.accessToken.reveal()).toBe(a.accessToken.reveal());
  });

  it("keeps the new tokens when the cache fails", async () => {
    const { issuer, client, set } = await setup();
    const services = createServices({ fetch: issuer.fetch, clock: issuer.clock });
    vi.spyOn(services.cache, "put").mockRejectedValue(new Error("full"));
    const renewer = new ZitadelTokenRenewer(
      client,
      new ZitadelSealer([ZitadelSecret.from("a".repeat(32))]),
      services,
    );
    await expect(renewer.renew(set)).resolves.toMatchObject({ idToken: expect.anything() });
  });

  it("uses the successor of a spent token for another resource", async () => {
    const { issuer, renewer, set } = await setup();
    await renewer.renew(set, { resource: "https://a.example" as never });
    await renewer.renew(set, { resource: "https://b.example" as never });
    expect(issuer.requests.map((one) => one.body.get("refresh_token"))).toEqual([
      "refresh-1",
      "refresh-2",
    ]);
    // The session of the first call holds refresh-2, which the second call spent.
    await renewer.renew(
      { ...set, refreshToken: { reveal: () => "refresh-2" } as never },
      {
        resource: "https://a.example" as never,
      },
    );
    expect(issuer.requests).toHaveLength(2);
  });

  it("keeps the scopes when the answer names none", async () => {
    const { renewer, set } = await setup();
    const scopes = ["openid", "orders"] as never;
    await expect(renewer.renew({ ...set, scopes })).resolves.toMatchObject({ scopes });
  });

  it.each(["invalid_grant", "invalid_request"])("treats %s as a refused renewal", async (error) => {
    const { issuer, renewer, set } = await setup();
    issuer.answers.set("/token", () => Response.json({ error }, { status: 400 }));
    await expect(renewer.renew(set)).rejects.toMatchObject({ code: "renewal_refused" });
  });

  it("refuses a set without a refresh token", async () => {
    const { renewer, set } = await setup();
    await expect(renewer.renew({ ...set, refreshToken: undefined })).rejects.toMatchObject({
      code: "renewal_refused",
    });
  });

  it("asks for the given scopes", async () => {
    const { set } = await setup();
    const grant = new ZitadelRefreshGrant(set.refreshToken as never, { scopes: ["a" as never] });
    expect(await text(grant)).toContain("refresh_token=refresh-1&scope=a");
  });
});

describe("the cached renewal", () => {
  it("has the form and the key that all libraries share", async () => {
    const { renewer, set, sealer, services } = await setup();
    const put = vi.spyOn(services.cache, "put");
    const next = await renewer.renew(set);
    const [key, sealed] = put.mock.calls[0] as unknown as [string, string];
    expect(key).toMatch(/^zitadel:renewal:[\w-]{43}$/);
    const stored = JSON.parse((await sealer.open("renewal", sealed)) as string) as object;
    expect(stored).toEqual({
      RefreshToken: next.refreshToken?.reveal(),
      Sets: {
        "": {
          AccessToken: next.accessToken.reveal(),
          ExpiresAt: next.expiresAt?.toISOString(),
          IDToken: next.idToken?.reveal() ?? "",
          Scopes: next.scopes.length > 0 ? next.scopes.map(String) : null,
        },
      },
    });
  });
});

const vectors = <T>(name: string): T =>
  JSON.parse(
    readFileSync(new URL(`../../../auth-testdata/vectors/${name}.json`, import.meta.url), "utf8"),
  ) as T;

describe("the shared refresh vectors", () => {
  type Case = { name: string; status: number; body: unknown; error: string | null };

  it.each(vectors<{ cases: Case[] }>("refresh").cases)("$name", async (one) => {
    const { issuer, renewer, set } = await setup();
    issuer.answers.set("/token", () => Response.json(one.body, { status: one.status }));
    const code = await renewer.renew(set).then(
      () => null,
      (error: { code: string }) => error.code,
    );
    expect(code).toBe(one.error);
  });
});
