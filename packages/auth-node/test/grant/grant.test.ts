import {
  ZitadelPublicCredential,
  ZitadelSealer,
  ZitadelSecret,
  ZitadelSignedCredential,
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
import { ZitadelAccessToken } from "../../src/credential/token.ts";
import { ZitadelDPoPSender } from "../../src/proof/dpop.ts";
import { fakeSigner } from "../../src/testkit/fakes.ts";
import { ZitadelFakeIssuer } from "../../src/testkit/issuer.ts";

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

type Case = { name: string; status: number; body: unknown; error: string | null };

describe("Send", () => {
  it("returns a token set with its expiry", async () => {
    const { issuer, set } = await setup();
    expect(set.expiresAt).toEqual(new Date(issuer.clock.now().getTime() + 300_000));
    expect(set.refreshToken?.reveal()).toBe("refresh-1");
  });

  it("round trip the sealed form", async () => {
    const { set } = await setup();
    expect(toWireTokens(fromWireTokens(toWireTokens(set)))).toEqual(toWireTokens(set));
  });

  it("sends the client ID, the grant and the scopes", async () => {
    const { issuer, client } = await setup();
    issuer.answers.set("/token", () =>
      Response.json({ access_token: "at", token_type: "bearer", expires_in: 60, scope: "a b" }),
    );
    const sent = await client.request(new ZitadelServiceGrant({ scopes: ["a", "b"] as never }));
    const form = issuer.requests.at(-1)?.body;
    expect(form?.get("client_id")).toBe("c");
    expect(form?.get("grant_type")).toBe("client_credentials");
    expect(form?.get("scope")).toBe("a b");
    expect(sent.accessToken.reveal()).toBe("at");
    expect(sent.scopes).toHaveLength(2);
  });
});

describe("SendRefusals", () => {
  it.each([
    [400, { error: "invalid_client", error_description: "secret" }, "server_refused"],
    [500, {}, "server_unavailable"],
    [200, {}, "token_invalid"],
  ])("maps the answer %s", async (status, body, code) => {
    const { issuer, client } = await setup();
    issuer.answers.set("/token", () => Response.json(body, { status }));
    await expect(client.request(new ZitadelServiceGrant())).rejects.toMatchObject({ code });
  });

  it("keeps the consent link and cause of a consent_required answer", async () => {
    const { issuer, client } = await setup();
    issuer.answers.set("/token", () =>
      Response.json(
        { error: "consent_required", consent_url: "https://login.example/consent", cause: "scope" },
        { status: 400 },
      ),
    );
    await expect(client.request(new ZitadelServiceGrant())).rejects.toMatchObject({
      code: "server_refused",
      consentUrl: "https://login.example/consent",
      consentCause: "scope",
    });
  });

  it.each([{ access_token: "at", token_type: "DPoP" }, { token_type: "Bearer" }])(
    "refuses the tokens %j",
    async (body) => {
      const { issuer, client } = await setup();
      issuer.answers.set("/token", () => Response.json(body));
      await expect(client.request(new ZitadelServiceGrant())).rejects.toMatchObject({
        code: "token_invalid",
      });
    },
  );

  it("refuses an answer of more than 1 MiB", async () => {
    const { issuer, client } = await setup();
    issuer.answers.set("/token", () =>
      Response.json({ access_token: "a".repeat(1024 * 1024), token_type: "Bearer" }),
    );
    await expect(client.request(new ZitadelServiceGrant())).rejects.toMatchObject({
      code: "server_unavailable",
    });
  });
});

describe("Revoke", () => {
  it("introspects and revokes with the right hint", async () => {
    const { issuer, client, set } = await setup();
    await expect(client.introspect(set.accessToken)).resolves.toMatchObject({ active: true });
    await client.revoke(set.refreshToken as never);
    expect(issuer.requests.at(-1)?.body.get("token_type_hint")).toBe("refresh_token");
  });

  it("revokes through the client", async () => {
    const { issuer, client, set } = await setup();
    await new ZitadelRevocation(client).revoke(set.accessToken);
    expect(issuer.requests.at(-1)?.body.get("token_type_hint")).toBe("access_token");
  });
});

describe("RenewOnceForParallelCallers", () => {
  it("renews once for parallel calls and keeps the result for late ones", async () => {
    const { issuer, renewer, set } = await setup();
    const [a, b] = await Promise.all([renewer.renew(set), renewer.renew(set)]);
    const late = await renewer.renew(set);
    expect(issuer.requests).toHaveLength(1);
    expect(b.accessToken.reveal()).toBe(a.accessToken.reveal());
    expect(late.accessToken.reveal()).toBe(a.accessToken.reveal());
  });

  it("renews once for twenty parallel callers", async () => {
    const { issuer, renewer, set } = await setup();
    const all = await Promise.all(Array.from({ length: 20 }, () => renewer.renew(set)));
    expect(issuer.requests).toHaveLength(1);
    expect(new Set(all.map((one) => one.accessToken.reveal())).size).toBe(1);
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

  it("keeps the scopes when the answer names none", async () => {
    const { renewer, set } = await setup();
    const scopes = ["openid", "orders"] as never;
    await expect(renewer.renew({ ...set, scopes })).resolves.toMatchObject({ scopes });
  });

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

describe("RenewRefused", () => {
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

  it("is unavailable, not refused, when the server is down", async () => {
    const { issuer, renewer, set } = await setup();
    issuer.answers.set("/token", () => new Response(null, { status: 503 }));
    await expect(renewer.renew(set)).rejects.toMatchObject({ code: "server_unavailable" });
  });
});

describe("Parameters", () => {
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

  it("asks for the given scopes", async () => {
    const { set } = await setup();
    const grant = new ZitadelRefreshGrant(set.refreshToken as never, { scopes: ["a" as never] });
    expect(await text(grant)).toContain("refresh_token=refresh-1&scope=a");
  });

  it("needs a login without a refresh token", async () => {
    await expect(new ZitadelRefreshGrant(undefined as never).parameters()).rejects.toMatchObject({
      code: "login_required",
    });
  });

  it("needs a signer and a subject for an assertion", async () => {
    await expect(new ZitadelAssertionGrant({} as never).parameters()).rejects.toMatchObject({
      code: "config_invalid",
    });
  });

  it("signs the subject and the audience into the assertion", async () => {
    const form = await new ZitadelAssertionGrant({
      signer: await fakeSigner(),
      subject: "u",
      audience: "https://id",
    }).parameters();
    const payload = form.get("assertion")?.split(".")[1] as string;
    expect(JSON.parse(atob(payload.replaceAll("-", "+").replaceAll("_", "/")))).toMatchObject({
      sub: "u",
      aud: "https://id",
    });
  });
});

describe("RenewTwoAPIsWithOneUseRefreshTokens", () => {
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

  it("renews each of two APIs once for twenty callers", async () => {
    const { issuer, renewer, set } = await setup();
    let valid = "refresh-1";
    let calls = 0;
    issuer.answers.set("/token", () => {
      const form = issuer.requests.at(-1)?.body;
      if (form?.get("refresh_token") !== valid) {
        return Response.json({ error: "invalid_grant" }, { status: 400 });
      }
      calls += 1;
      valid = `next-${calls}`;
      return Response.json({
        access_token: form.get("resource"),
        token_type: "Bearer",
        refresh_token: valid,
      });
    });
    await Promise.all(
      Array.from({ length: 20 }, async (_, at) => {
        const resource = (at % 2 ? "https://b.example" : "https://a.example") as never;
        const next = await renewer.renew(set, { resource });
        expect(next.accessToken.reveal()).toBe(resource);
      }),
    );
    expect(calls).toBe(2);
  });
});

const refreshes = (
  {
    cases: [
      {
        name: "renewed",
        status: 200,
        body: {
          access_token: "new",
          token_type: "Bearer",
          expires_in: 3600,
          refresh_token: "r2",
        },
        error: null,
      },
      {
        name: "invalid grant",
        status: 400,
        body: {
          error: "invalid_grant",
        },
        error: "renewal_refused",
      },
      {
        name: "invalid request",
        status: 400,
        body: {
          error: "invalid_request",
        },
        error: "renewal_refused",
      },
      {
        name: "invalid client",
        status: 401,
        body: {
          error: "invalid_client",
        },
        error: "server_refused",
      },
      {
        name: "server error",
        status: 500,
        body: {},
        error: "server_unavailable",
      },
      {
        name: "too many requests",
        status: 429,
        body: {},
        error: "server_unavailable",
      },
    ],
  } as { cases: Case[] }
).cases;

describe("RefreshVectors", () => {
  it.each(refreshes)("$name", async (one) => {
    const { issuer, renewer, set } = await setup();
    issuer.answers.set("/token", () => Response.json(one.body, { status: one.status }));
    const code = await renewer.renew(set).then(
      () => null,
      (error: { code: string }) => error.code,
    );
    expect(code).toBe(one.error);
  });
});

async function dpopClient(
  answer: (request: Request) => Response | Promise<Response>,
  algorithms: readonly string[] | undefined = ["ES256"],
) {
  const calls: { url: string; dpop: string | null; assertion: string | null }[] = [];
  const services = createServices({
    fetch: async (input, init) => {
      const request = new Request(input as string, init);
      const body = new URLSearchParams(await request.clone().text());
      calls.push({
        url: request.url,
        dpop: request.headers.get("dpop"),
        assertion: body.get("client_assertion"),
      });
      return answer(request);
    },
  });
  const client = new ZitadelTokenClient({
    metadata: async () => ({
      issuer: "https://id.example",
      tokenEndpoint: "https://id.example/token",
      introspectionEndpoint: "https://id.example/introspect",
      revocationEndpoint: "https://id.example/revoke",
      dpopSigningAlgValuesSupported: algorithms,
    }),
    credential: new ZitadelSignedCredential(await fakeSigner()),
    services,
    clientId: "app" as never,
  }).withDpop(new ZitadelDPoPSender(await fakeSigner()));
  return { client, calls };
}

const claimsOf = (proof: string | null) =>
  JSON.parse(
    atob((proof as string).split(".")[1]?.replace(/-/g, "+").replace(/_/g, "/") ?? ""),
  ) as Record<string, unknown>;

const grantOfAService = { parameters: async () => new URLSearchParams({ grant_type: "x" }) };

const answer = (status: number, body: object, headers: Record<string, string> = {}) =>
  Response.json(body, { status, headers });

describe("ADPoPTokenRequest", () => {
  it("sends a proof, takes the nonce and keeps it, also with another credential", async () => {
    const { client, calls } = await dpopClient((request) => {
      return claimsOf(request.headers.get("dpop")).nonce === "n-1"
        ? answer(200, { access_token: "at", token_type: "dpop" })
        : answer(400, { error: "use_dpop_nonce" }, { "dpop-nonce": "n-1" });
    });
    await expect(client.request(grantOfAService)).resolves.toMatchObject({});
    expect(calls).toHaveLength(2);
    expect(claimsOf(calls[1]?.dpop ?? null)).toMatchObject({
      htm: "POST",
      htu: "https://id.example/token",
    });
    expect(claimsOf(calls[1]?.dpop ?? null)).not.toHaveProperty("ath");
    await client.request(grantOfAService);
    await client
      .withCredential(new ZitadelPublicCredential("app" as never))
      .request(grantOfAService);
    expect(calls).toHaveLength(4);
  });
});

const askForNonce = (request: Request) => {
  if (claimsOf(request.headers.get("dpop")).nonce !== "n-1") {
    return answer(400, { error: "use_dpop_nonce" }, { "dpop-nonce": "n-1" });
  }
  return request.url.endsWith("/revoke") ? new Response("") : answer(200, { active: true });
};

const tokenCalls = [
  {
    path: "introspect",
    call: (client: ZitadelTokenClient) => client.introspect(ZitadelAccessToken.from("at")),
  },
  {
    path: "revoke",
    call: (client: ZitadelTokenClient) => client.revoke(ZitadelAccessToken.from("at")),
  },
];

describe("ADPoPIntrospectionAndRevocation", () => {
  it.each(tokenCalls)("sends a proof on $path", async ({ path, call }) => {
    const { client, calls } = await dpopClient(() => answer(200, { active: true }));
    await call(client);
    expect(calls).toHaveLength(1);
    expect(claimsOf(calls[0]?.dpop ?? null)).toMatchObject({
      htm: "POST",
      htu: `https://id.example/${path}`,
    });
    expect(claimsOf(calls[0]?.dpop ?? null)).not.toHaveProperty("ath");
    expect(claimsOf(calls[0]?.dpop ?? null)).not.toHaveProperty("nonce");
  });

  it.each(tokenCalls)(
    "tries $path once more with the nonce and a fresh client assertion",
    async ({ call }) => {
      const { client, calls } = await dpopClient(askForNonce);
      await call(client);
      expect(calls).toHaveLength(2);
      expect(claimsOf(calls[1]?.dpop ?? null)).toMatchObject({ nonce: "n-1" });
      expect(calls[1]?.assertion).not.toBe(calls[0]?.assertion);
      await call(client);
      expect(calls).toHaveLength(3);
    },
  );

  it.each(tokenCalls)("tries $path only once more", async ({ call }) => {
    const { client, calls } = await dpopClient(() =>
      answer(400, { error: "use_dpop_nonce" }, { "dpop-nonce": crypto.randomUUID() }),
    );
    await expect(call(client)).rejects.toMatchObject({ serverError: "use_dpop_nonce" });
    expect(calls).toHaveLength(2);
  });

  it.each(tokenCalls)("asks on $path a server that lists no algorithm", async ({ call }) => {
    const { client, calls } = await dpopClient(() => answer(200, { active: true }), []);
    await call(client);
    expect(calls).toHaveLength(1);
    expect(calls[0]?.dpop).not.toBeNull();
  });

  it.each(tokenCalls)("sends no proof on $path without DPoP", async ({ call }) => {
    const { issuer, client } = await setup();
    await call(client);
    expect(issuer.requests).toHaveLength(1);
    expect(issuer.requests[0]?.headers.has("dpop")).toBe(false);
  });
});

describe("ADPoPClientNeverTakesABearerToken", () => {
  const bearer = () => answer(200, { access_token: "at", token_type: "Bearer" });

  it("refuses a bearer answer", async () => {
    const { client } = await dpopClient(bearer);
    await expect(client.request(grantOfAService)).rejects.toMatchObject({
      code: "proof_invalid",
      standard: "RFC 9449",
    });
  });

  it.each([[undefined], [["EdDSA"]]])("asks no server that lists %j", async (algorithms) => {
    const { client, calls } = await dpopClient(bearer, algorithms ?? []);
    await expect(client.request(grantOfAService)).rejects.toMatchObject({
      code: "server_refused",
    });
    expect(calls).toHaveLength(0);
  });

  it("tries a server that keeps asking for a nonce only once more", async () => {
    const { client, calls } = await dpopClient(() =>
      answer(400, { error: "use_dpop_nonce" }, { "dpop-nonce": "n" }),
    );
    await expect(client.request(grantOfAService)).rejects.toMatchObject({
      code: "server_refused",
      serverError: "use_dpop_nonce",
    });
    expect(calls).toHaveLength(2);
  });
});
