import { ZitadelIssuer, ZitadelProjectId, ZitadelScope } from "../../src/identifier/identifier.ts";
import { ZitadelAuth } from "../../src/auth.ts";
import { ZitadelV4Dialect, ZitadelV5Dialect } from "../../src/dialect/dialect.ts";
import { ZitadelSealer } from "../../src/credential/credential.ts";
import { fakeUser, fakeSigner } from "../../src/testkit/fakes.ts";
import { ZitadelFakeIssuer } from "../../src/testkit/issuer.ts";
import type { ZitadelResourceTokenError } from "../../src/token/token.ts";
import { ZitadelAccessToken, ZitadelRefreshToken } from "../../src/credential/token.ts";
import { ZitadelMemoryCache } from "../../src/port/port.ts";
import type { ZitadelSigner } from "../../src/jose/jose.ts";

async function setup(dialect?: ZitadelV4Dialect) {
  const issuer = await ZitadelFakeIssuer.create();
  const auth = new ZitadelAuth(issuer.config(), {
    fetch: issuer.fetch,
    clock: issuer.clock,
    ...(dialect && { dialect }),
  });
  const tokenCalls = () => issuer.requests.filter((one) => one.url.pathname === "/token");
  return { issuer, auth, tokenCalls };
}

const api = "https://api.example" as never;

const loggedOut = () => fakeUser().with({ requestedResources: new Map([[api, undefined]]) });

function loggedIn(clock: { now(): Date }, resources: [never, never][]) {
  const base = fakeUser({ clock });
  return base.with({
    tokens: { ...base.tokens, refreshToken: { reveal: () => "old" } as never },
    requestedResources: new Map(resources),
  });
}

const file = {
  audience: [
    {
      accepted: true,
      aud: ["287456"],
      dialect: "v4",
      name: "v4 with a project",
      project: "287456",
      resource: "https://payroll.example.com",
    },
    {
      accepted: false,
      aud: ["https://payroll.example.com"],
      dialect: "v4",
      name: "v4 with a project, only the resource",
      project: "287456",
      resource: "https://payroll.example.com",
    },
    {
      accepted: true,
      aud: ["https://payroll.example.com"],
      dialect: "v4",
      name: "v4 without a project",
      resource: "https://payroll.example.com",
    },
    {
      accepted: false,
      aud: ["287456"],
      dialect: "v4",
      name: "v4 without a project, another audience",
      resource: "https://payroll.example.com",
    },
    {
      accepted: false,
      aud: ["287456"],
      dialect: "v5",
      name: "v5 ignores the project",
      project: "287456",
      resource: "https://payroll.example.com",
    },
    {
      accepted: false,
      aud: ["https://payroll.example.com/"],
      dialect: "v5",
      name: "a slash is another address",
      resource: "https://payroll.example.com",
    },
  ],
  payloads: [
    {
      json: {
        id: "s1",
        user_id: "ada",
        tokens: {
          access_token: "access-1",
          expires_at: 1700003600,
          refresh_token: "refresh-1",
        },
        resources: {
          "https://api.example.com": {
            access_token: "access-2",
            expires_at: 1700003600,
          },
          "https://calendar.example.com": {},
          "https://payroll.example.com": {
            project: "287456",
          },
        },
        created_at: 1700000000,
        last_used: 1700000000,
      },
      name: "session",
      now: 1700000000,
      purpose: "session",
      sealed:
        "AYdqNb0uu-dJ2dZBHCujumz9OpuAEZ_esZ3J1zmtuGQC4V3Gq_YIigdZgX9WB4jDbx7ekmItdZh7fUWjeeKZIMykfoKglDzNynIFk6pntMR82qQbzyCNulDtuqRZVVqF-JsKhJujZbnxZlmmEvpCwDIqVWV1l-3pRTYw754etN6pZ831TB2Z_wUiFw9svsetOt-HwqMOSxufQqzWLURMo6QtLEkYGVu7iN4xqlhqLY-IPoT-Tx8znBzUvduotZLKAH42Ih488zmv4Bi8UdVc-Zab-tOz900L7a1hxZcIgjJm1sDiVEMiKeOSg3rR4QL06TJvXzHVGaKYVDlJQK2Q-7oBst5sfhiGvdAxMCXeBCZbLjvlQynzioHwvE-D9F3fCNFqs1ATWKWBKN0BBgHmpUR4ezfVYjAYWUMmYgBvRVq_Zd7BBcftTRci7dZqc0Z_fNUWYA8rOqExFSgPNN5FiFHN-R4GF3XEHTMogIjDcwOZ",
    },
    {
      json: [
        {
          state: "state-1",
          nonce: "nonce-1",
          verifier: "verifier-1",
          return_to: "/home",
          created_at: 1700000000,
          resources: ["https://calendar.example.com", "https://payroll.example.com"],
          projects: {
            "https://payroll.example.com": "287456",
          },
        },
      ],
      name: "login attempts",
      now: 1700000000,
      purpose: "attempt",
      sealed:
        "AXLntN22yAsJZFqsj0AII_9vcfrxC6Xg0Ft1XGorCjxKz-zJKfpiqobwWJTOyPsowtLEYNU48lebUxwIOw6i4n8WbiHbEDfWO49acFeCisOMMXvulgPQbtrKe61KrCqUdcDGDHZd-0u2qHSSk015n25wul4jYrkodXEQ4rlHXcLG7hbt8X0CNJAdaIBRWAUn_8UHamKFvcyOiM0rpEQI4uS6tYwMJKBnCAcjXSyf4RWptSgrDQ-YiYsbQRh-qn_MGyz7eDWth1o0j9i6d0_rBCCxGy27_a07K5Hb1WyHxtlwJIF7IKp-0xwmFS1gOZj_rBTIjOamiokgqnsIRYfrhs2nkAqK39o",
    },
  ],
  secret: "0123456789abcdef0123456789abcdef",
} as {
  readonly audience: readonly {
    readonly name: string;
    readonly accepted: boolean;
    readonly aud: readonly string[];
    readonly dialect: "v4" | "v5";
    readonly project?: string;
    readonly resource: string;
  }[];
};

describe("AResourceWithoutAGrantOnNextgenNeedsALogin", () => {
  it.each([
    [
      "asks for a login for a resource without its own grant",
      new ZitadelV5Dialect(),
      {
        code: "login_required",
        details: {
          loginUrl: new URL(
            "https://app.example.com/auth/login?resource=https%3A%2F%2Fapi.example",
          ),
        },
      },
    ],
    [
      "keeps the refusal of the target on ZITADEL v4",
      new ZitadelV4Dialect(),
      { code: "server_refused" },
    ],
  ])("%s", async (_name, dialect, expected) => {
    const { issuer } = await setup();
    const auth = new ZitadelAuth(issuer.config(), {
      fetch: issuer.fetch,
      clock: issuer.clock,
      ...(dialect && { dialect }),
    });
    issuer.answers.set("/token", () => Response.json({ error: "invalid_target" }, { status: 400 }));
    const session = loggedIn(issuer.clock, [[api, undefined as never]]);
    await expect(auth.tokens.accessTokenFor(session, api)).rejects.toMatchObject(expected);
  });

  it("keeps a refusal of the scope", async () => {
    const { issuer } = await setup();
    const auth = new ZitadelAuth(issuer.config(), {
      fetch: issuer.fetch,
      clock: issuer.clock,
      dialect: new ZitadelV5Dialect(),
    });
    const api = "https://api.example" as never;
    issuer.answers.set("/token", () => Response.json({ error: "invalid_scope" }, { status: 400 }));
    const base = fakeUser({ clock: issuer.clock });
    const session = base.with({
      tokens: { ...base.tokens, refreshToken: ZitadelRefreshToken.from("r") },
      requestedResources: new Map([[api, undefined]]),
    });
    await expect(auth.tokens.accessTokenFor(session, api)).rejects.toMatchObject({
      code: "server_refused",
    });
  });
});

describe("AccessTokenForAnotherAPI", () => {
  it("adds a token for another API and keeps the rotated refresh token", async () => {
    const { auth, issuer, tokenCalls } = await setup();
    const base = fakeUser({ clock: issuer.clock });
    const session = base.with({
      tokens: { ...base.tokens, refreshToken: { reveal: () => "old" } as never },
      requestedResources: new Map([[api, undefined]]),
    });
    const next = await auth.tokens.accessTokenFor(session, api);
    expect(next.accessTokenFor(api).reveal()).toBeDefined();
    expect(next.tokens.refreshToken?.reveal()).toBe("refresh-1");
    expect(tokenCalls()[0]?.body.get("resource")).toBe("https://api.example");
    await expect(auth.tokens.accessTokenFor(next, api)).resolves.toBe(next);
  });

  it("needs a refresh token", async () => {
    const { auth } = await setup();
    await expect(auth.tokens.accessTokenFor(loggedOut(), api)).rejects.toMatchObject({
      code: "login_required",
    });
  });

  it("gives the token of a session", async () => {
    const { auth } = await setup();
    const token = await auth.tokens.session(fakeUser()).token();
    expect(token.reveal()).toBe("fake-access-token");
  });
});

describe("AccessTokenForChecksTheAudienceOfANewToken", () => {
  // ZITADEL v4 ignores the resource, so the audience names the project.
  it.each([
    ["without the project", "287", "999"],
    ["with another audience only", "287", "https://api.example"],
  ])("refuses a new v4 token %s", async (_name, project, audience) => {
    const { auth, issuer } = await setup(new ZitadelV4Dialect());
    const access = await issuer.token({ aud: audience });
    issuer.answers.set("/token", () =>
      Response.json({ access_token: access, token_type: "Bearer", expires_in: 60 }),
    );
    const session = loggedIn(issuer.clock, [[api, project as never]]);
    await expect(auth.tokens.accessTokenFor(session, api)).rejects.toMatchObject({
      code: "token_invalid",
    });
  });

  it("accepts a new v4 token with the project", async () => {
    const { auth, issuer } = await setup(new ZitadelV4Dialect());
    const access = await issuer.token({ aud: ["287"] });
    issuer.answers.set("/token", () =>
      Response.json({ access_token: access, token_type: "Bearer", expires_in: 60 }),
    );
    const session = loggedIn(issuer.clock, [[api, "287" as never]]);
    const next = await auth.tokens.accessTokenFor(session, api);
    expect(next.accessTokenFor(api).reveal()).toBe(access);
  });

  it("refuses a new token without the resource, on other servers", async () => {
    const { issuer } = await setup();
    const auth = new ZitadelAuth(issuer.config(), {
      fetch: issuer.fetch,
      clock: issuer.clock,
      dialect: new ZitadelV5Dialect(),
    });
    const access = await issuer.token({ aud: "https://other.example" });
    issuer.answers.set("/token", () =>
      Response.json({ access_token: access, token_type: "Bearer", expires_in: 60 }),
    );
    const session = loggedIn(issuer.clock, [[api, undefined as never]]);
    await expect(auth.tokens.accessTokenFor(session, api)).rejects.toMatchObject({
      code: "token_invalid",
    });
  });
});

describe("AccessTokenForRefusesAResourceThatTheLoginDidNotAskFor", () => {
  it("refuses a resource that the login did not ask for", async () => {
    const { auth, issuer, tokenCalls } = await setup();
    const session = loggedIn(issuer.clock, []);
    await expect(auth.tokens.accessTokenFor(session, api)).rejects.toMatchObject({
      code: "config_invalid",
      details: { field: "resource" },
    });
    expect(tokenCalls()).toHaveLength(0);
  });
});

describe("AssertionAndRevoke", () => {
  it("asserts and revokes", async () => {
    const { auth, issuer, tokenCalls } = await setup();
    const source = auth.tokens.assertion("robot" as never, await fakeSigner());
    await expect(source.token()).resolves.toBeDefined();
    expect(tokenCalls()[0]?.body.get("grant_type")).toContain("jwt-bearer");
    expect(() => auth.tokens.assertion("" as never, undefined as never)).toThrow("config_invalid");
    await auth.tokens.revoke(ZitadelRefreshToken.from("r"));
    expect(issuer.revoked).toEqual(["r"]);
  });
});

describe("OnlyZitadelV4NamesTheProjectAndReplacesTheAccessToken", () => {
  it("does not name a project on other servers", async () => {
    const { issuer } = await setup();
    const auth = new ZitadelAuth(issuer.config(), {
      fetch: issuer.fetch,
      clock: issuer.clock,
      dialect: new ZitadelV5Dialect(),
    });
    const api = "https://api.example" as never;
    const access = await issuer.token({ aud: ["https://api.example"] });
    issuer.answers.set("/token", () =>
      Response.json({ access_token: access, token_type: "Bearer", expires_in: 60 }),
    );
    const base = fakeUser({ clock: issuer.clock });
    const session = base.with({
      tokens: { ...base.tokens, refreshToken: ZitadelRefreshToken.from("r") },
      requestedResources: new Map([[api, "287" as never]]),
    });
    const next = await auth.tokens.accessTokenFor(session, api);
    expect(next.accessTokenFor(api).reveal()).toBe(access);
    expect(next.accessToken().reveal()).toBe("fake-access-token");
  });
});

describe("ResourceVectorAudiences", () => {
  it.each(file.audience)("$name", async (one) => {
    const issuer = await ZitadelFakeIssuer.create();
    const v4 = one.dialect === "v4";
    const auth = new ZitadelAuth(issuer.config(), {
      fetch: issuer.fetch,
      clock: issuer.clock,
      dialect: v4 ? new ZitadelV4Dialect() : new ZitadelV5Dialect(),
    });
    const access = await issuer.token({ aud: one.aud });
    issuer.answers.set("/token", () =>
      Response.json({
        access_token: access,
        token_type: "Bearer",
        refresh_token: "rotated",
        expires_in: 60,
      }),
    );
    const resource = one.resource as never;
    const base = fakeUser({ clock: issuer.clock });
    const session = base.with({
      tokens: { ...base.tokens, refreshToken: { reveal: () => "old" } as never },
      requestedResources: new Map([[resource, one.project as never]]),
    });
    const outcome = await auth.tokens.accessTokenFor(session, resource).then(
      (next) => ({ accepted: true, next }),
      (error: ZitadelResourceTokenError) => ({ accepted: false, next: error.session }),
    );
    expect(outcome.accepted).toBe(one.accepted);
    // The refused token is not kept, the rotated refresh token is.
    expect(outcome.next.resourceTokens.has(resource)).toBe(one.accepted);
    expect(outcome.next.tokens.refreshToken?.reveal()).toBe("rotated");
    expect(outcome.next.accessToken().reveal()).toBe(v4 ? access : "fake-access-token");
  });
});

describe("AServiceTokenWaitCanBeCancelled", () => {
  it("rejects the cancelled wait and keeps the fetch for the other callers", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    let open: () => void = () => undefined;
    const gate = new Promise<void>((resolve) => {
      open = resolve;
    });
    const fetch: typeof globalThis.fetch = async (input, init) => {
      if (new URL(String(input instanceof Request ? input.url : input)).pathname === "/token") {
        await gate;
      }
      return issuer.fetch(input, init);
    };
    const auth = new ZitadelAuth(issuer.config(), { fetch, clock: issuer.clock });
    const source = auth.tokens.service({ scopes: [ZitadelScope.from("a")] });
    const controller = new AbortController();
    const cancelled = source.token({ signal: controller.signal });
    const waiting = source.token();
    controller.abort(new Error("stop waiting"));
    await expect(cancelled).rejects.toThrow("stop waiting");
    open();
    expect((await waiting).reveal()).toBeTruthy();
    expect(issuer.requests.filter((one) => one.url.pathname === "/token")).toHaveLength(1);
  });
});

describe("ServiceTokensAreCachedUntilTheyExpire", () => {
  it("fetches once and again shortly before expiry", async () => {
    const { issuer, auth, tokenCalls } = await setup();
    const source = auth.tokens.service({ scopes: [ZitadelScope.from("a")] });
    await Promise.all([source.token(), source.token()]);
    await source.token();
    expect(tokenCalls()).toHaveLength(1);
    issuer.clock.advance(271);
    await source.token();
    expect(tokenCalls()).toHaveLength(2);
  });

  it("keeps the cached token of each issuer apart", async () => {
    const { issuer } = await setup();
    const cache = new ZitadelMemoryCache({ clock: issuer.clock });
    let count = 0;
    issuer.answers.set("/token", () => {
      count += 1;
      return Response.json({
        access_token: `at-${count}`,
        expires_in: 3600,
        token_type: "Bearer",
      });
    });
    const serverMetadata = {
      tokenEndpoint: `${issuer.issuer}/token`,
      keysUrl: `${issuer.issuer}/keys`,
    };
    const config = issuer.config();
    const token = async (other: string) => {
      const auth = new ZitadelAuth(
        { ...config, issuer: ZitadelIssuer.from(other) },
        {
          fetch: issuer.fetch,
          clock: issuer.clock,
          cache,
          serverMetadata: { ...serverMetadata, issuer: ZitadelIssuer.from(other) },
        },
      );
      return (await auth.tokens.service().token()).reveal();
    };
    const first = await token("https://first.example.com");
    const second = await token("https://second.example.com");
    expect([first, second]).toEqual(["at-1", "at-2"]);
    expect(await token("https://first.example.com")).toBe("at-1");
  });

  it("keeps one source for each set of scopes", async () => {
    const { auth } = await setup();
    expect(auth.tokens.service()).toBe(auth.tokens.service());
  });

  it("has the form and the key that all libraries share", async () => {
    const { auth } = await setup();
    const put = vi.spyOn(auth.services.cache, "put");
    const token = await auth.tokens.service().token();
    const [key, sealed] = put.mock.calls.find(([name]) =>
      name.startsWith("zitadel:token:"),
    ) as unknown as [string, string];
    expect(key).toMatch(/^zitadel:token:[\w-]{43}$/);
    const sealer = new ZitadelSealer(auth.config.secrets ?? []);
    const stored = JSON.parse((await sealer.open("service-token", sealed)) as string) as object;
    expect(stored).toEqual({ Token: token.reveal(), Expires: expect.any(String) });
  });

  it("asks for the audience of each project", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const bodies: string[] = [];
    const auth = new ZitadelAuth(issuer.config(), {
      clock: issuer.clock,
      dialect: new ZitadelV4Dialect(),
      fetch: async (input, init) => {
        const request = new Request(input, init);
        if (request.url.endsWith("/token")) {
          bodies.push(await request.clone().text());
        }
        return issuer.fetch(request);
      },
    });
    await auth.tokens.service({ projects: [ZitadelProjectId.from("287")] }).token();
    expect(new URLSearchParams(bodies[0]).get("scope")).toContain("project:id:287:aud");
  });
});

describe("BoundTokensAreNotSharedBetweenKeys", () => {
  it("caches one token per key", async () => {
    const { issuer } = await setup();
    const cache = new ZitadelMemoryCache({ clock: issuer.clock });
    let count = 0;
    issuer.answers.set("/token", () => {
      count += 1;
      const bound = { token_type: count === 1 ? "Bearer" : "DPoP" };
      return Response.json({ access_token: `at-${count}`, expires_in: 3600, ...bound });
    });
    const serverMetadata = {
      issuer: issuer.issuer,
      tokenEndpoint: `${issuer.issuer}/token`,
      keysUrl: `${issuer.issuer}/keys`,
      dpopSigningAlgValuesSupported: ["ES256"],
    };
    const config = issuer.config();
    const token = async (dpop?: ZitadelSigner) => {
      const auth = new ZitadelAuth(config, {
        fetch: issuer.fetch,
        clock: issuer.clock,
        cache,
        serverMetadata,
        ...(dpop && { dpop }),
      });
      return (await auth.tokens.service().token()).reveal();
    };
    const [first, second] = [await fakeSigner(), await fakeSigner()];
    expect([await token(), await token(first), await token(second)]).toEqual([
      "at-1",
      "at-2",
      "at-3",
    ]);
    expect([await token(first), await token()]).toEqual(["at-2", "at-1"]);
  });
});

describe("a revoked service token", () => {
  class HookedCache extends ZitadelMemoryCache {
    broken = false;
    beforePut: ((key: string) => Promise<void>) | undefined;

    override async get(key: string): Promise<string | undefined> {
      if (this.broken && key.startsWith("zitadel:token:")) {
        throw new Error("down");
      }
      return super.get(key);
    }

    override async put(key: string, value: string, lifeSeconds: number): Promise<void> {
      if (this.broken && key.startsWith("zitadel:token:")) {
        throw new Error("down");
      }
      const hook = key.startsWith("zitadel:token:") ? this.beforePut : undefined;
      if (hook !== undefined) {
        this.beforePut = undefined;
        await hook(key);
      }
      return super.put(key, value, lifeSeconds);
    }
  }

  async function hooked() {
    const issuer = await ZitadelFakeIssuer.create();
    let count = 0;
    issuer.answers.set("/token", () =>
      Response.json({ access_token: `at-${++count}`, token_type: "Bearer", expires_in: 3600 }),
    );
    const cache = new HookedCache({ clock: issuer.clock });
    const create = () =>
      new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock, cache });
    return { issuer, cache, create, auth: create() };
  }

  it("leaves the source and the cache", async () => {
    const { auth, create } = await hooked();
    const source = auth.tokens.service();
    const first = await source.token();

    await auth.tokens.revoke(ZitadelAccessToken.from("other"));
    expect((await create().tokens.service().token()).reveal()).toBe("at-1");
    await auth.tokens.revoke(first);

    expect((await create().tokens.service().token()).reveal()).toBe("at-2");
    expect((await source.token()).reveal()).not.toBe("at-1");
  });

  it("is revoked at the server though the cache fails", async () => {
    const { issuer, cache, auth } = await hooked();
    const source = auth.tokens.service();
    const first = await source.token();
    cache.broken = true;

    await auth.tokens.revoke(first);

    expect(issuer.revoked).toEqual(["at-1"]);
  });

  it("does not stay in the cache when it is revoked while it is stored", async () => {
    const { cache, auth } = await hooked();
    let stored = "";
    cache.beforePut = async (key) => {
      stored = key;
      await auth.tokens.revoke(ZitadelAccessToken.from("at-1"));
    };

    await auth.tokens.service().token();

    await expect(cache.get(stored)).resolves.toBe("");
  });
});

describe("AnAssertionTokenBelongsToItsSigner", () => {
  it("asks again for another key under the same names", async () => {
    const { auth, tokenCalls } = await setup();
    await auth.tokens.assertion("robot" as never, await fakeSigner()).token();
    await auth.tokens.assertion("robot" as never, await fakeSigner()).token();
    expect(tokenCalls()).toHaveLength(2);
  });
});
