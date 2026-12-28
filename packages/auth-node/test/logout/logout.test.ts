import { constants, generateKeyPairSync, sign, type KeyObject } from "node:crypto";
import { ZitadelProjectId } from "../../src/identifier/identifier.ts";
import { ZitadelSecret } from "../../src/credential/credential.ts";
import {
  ZitadelAccessToken,
  ZitadelIdToken,
  ZitadelRefreshToken,
} from "../../src/credential/credential.ts";
import { ZitadelAuth } from "../../src/auth.ts";
import { ZitadelSealer } from "../../src/credential/credential.ts";
import { ZitadelMemoryStore, ZitadelStoredSession } from "../../src/session/sources.ts";
import { fakeSigner, fakeUser } from "../../src/testkit/fakes.ts";
import { ZitadelFakeIssuer } from "../../src/testkit/issuer.ts";
import { ZitadelMemoryCache } from "../../src/port/port.ts";

class OtherIssuer extends ZitadelFakeIssuer {
  static async at(issuer: string): Promise<OtherIssuer> {
    return new OtherIssuer(await fakeSigner(), issuer);
  }
}

async function setup(
  options: { readonly issuer?: ZitadelFakeIssuer; readonly cache?: ZitadelMemoryCache } = {},
) {
  const issuer = options.issuer ?? (await ZitadelFakeIssuer.create());
  const store = new ZitadelMemoryStore();
  const config = issuer.config();
  const source = new ZitadelStoredSession({
    store,
    sealer: new ZitadelSealer(config.secrets ?? []),
    lifetime: { idleSeconds: 3600, maxSeconds: 86_400 },
    clock: issuer.clock,
  });
  const auth = new ZitadelAuth(config, {
    fetch: issuer.fetch,
    clock: issuer.clock,
    sessionSource: source,
    ...(options.cache && { cache: options.cache }),
  });
  const session = fakeUser({
    clock: issuer.clock,
    serverSessionId: "server-session-1" as never,
    tokens: {
      accessToken: ZitadelAccessToken.from("fake-access-token"),
      idToken: ZitadelIdToken.from("id-token"),
      scopes: [],
    } as never,
  });
  const cookie = (await source.save(session))[0]?.split(";")[0] as string;
  const request = new Request("https://app.example.com/logout", { headers: { cookie } });
  const post = async (
    claims: Record<string, unknown>,
    type = "JWT",
    header: Record<string, unknown> = { typ: type },
  ) => {
    const token = await issuer.token(
      {
        aud: issuer.clientId,
        sid: "server-session-1",
        jti: "1",
        events: { "http://schemas.openid.net/event/backchannel-logout": {} },
        ...claims,
      },
      header,
    );
    return auth.logout.backChannel().receive(
      new Request("https://app.example.com/auth/backchannel-logout", {
        method: "POST",
        body: new URLSearchParams({ logout_token: token }),
      }),
    );
  };
  return { issuer, store, auth, session, request, post };
}

const logoutEvent = "http://schemas.openid.net/event/backchannel-logout";

const rsaPair = generateKeyPairSync("rsa", { modulusLength: 2048 });
const otherPair = generateKeyPairSync("rsa", { modulusLength: 2048 });
const signingKeys: Record<string, KeyObject> = {
  "rsa-1": rsaPair.privateKey,
};

function publicMembers(key: KeyObject): Record<string, string> {
  return key.export({ format: "jwk" }) as Record<string, string>;
}

function jws(
  header: string,
  claims: string | Buffer,
  how: { key?: KeyObject; signature?: string | ((input: string) => string) } = {},
): string {
  const input = [header, claims].map((part) => Buffer.from(part).toString("base64url")).join(".");
  if (typeof how.signature === "string") {
    return `${input}.${how.signature}`;
  }
  if (how.signature !== undefined) {
    return `${input}.${how.signature(input)}`;
  }
  const { alg, ALG, kid } = JSON.parse(header) as Record<string, string>;
  const key = how.key ?? (signingKeys[kid ?? ""] as KeyObject);
  const signature = sign("sha256", Buffer.from(input), {
    key,
    dsaEncoding: "ieee-p1363",
    ...((alg ?? ALG) === "PS256" && { padding: constants.RSA_PKCS1_PSS_PADDING, saltLength: 32 }),
  });
  return `${input}.${signature.toString("base64url")}`;
}

const file = {
  cases: [
    {
      name: "by session",
      token: jws(
        '{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}',
        '{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"a","sid":"s1"}',
      ),
      accepted: true,
    },
    {
      name: "by user, type JWT",
      token: jws(
        '{"alg":"RS256","kid":"rsa-1","typ":"JWT"}',
        '{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"b","sub":"ada"}',
      ),
      accepted: true,
    },
    {
      name: "no event",
      token: jws(
        '{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}',
        '{"aud":"app","exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"c","sid":"s1"}',
      ),
      accepted: false,
    },
    {
      name: "with nonce",
      token: jws(
        '{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}',
        '{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"d","nonce":"n","sid":"s1"}',
      ),
      accepted: false,
    },
    {
      name: "wrong audience",
      token: jws(
        '{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}',
        '{"aud":"other","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"e","sid":"s1"}',
      ),
      accepted: false,
    },
    {
      name: "wrong issuer",
      token: jws(
        '{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}',
        '{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://evil.example.com","jti":"f","sid":"s1"}',
      ),
      accepted: false,
    },
    {
      name: "expired",
      token: jws(
        '{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}',
        '{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1799996400,"iat":1799996300,"iss":"https://zitadel.example.com","jti":"g","sid":"s1"}',
      ),
      accepted: false,
    },
    {
      name: "no token ID",
      token: jws(
        '{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}',
        '{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","sid":"s1"}',
      ),
      accepted: false,
    },
    {
      name: "type with the application prefix",
      token: jws(
        '{"alg":"RS256","kid":"rsa-1","typ":"application/logout+jwt"}',
        '{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"l","sid":"s1"}',
      ),
      accepted: true,
    },
    {
      name: "empty type",
      token: jws(
        '{"alg":"RS256","kid":"rsa-1","typ":""}',
        '{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"m","sid":"s1"}',
      ),
      accepted: false,
    },
    {
      name: "type that is a number",
      token: jws(
        '{"alg":"RS256","kid":"rsa-1","typ":5}',
        '{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"n","sid":"s1"}',
      ),
      accepted: false,
    },
    {
      name: "type that is null",
      token: jws(
        '{"alg":"RS256","kid":"rsa-1","typ":null}',
        '{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"o","sid":"s1"}',
      ),
      accepted: false,
    },
    {
      name: "empty token ID",
      token: jws(
        '{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}',
        '{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"","sid":"s1"}',
      ),
      accepted: false,
    },
    {
      name: "no user and no session",
      token: jws(
        '{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}',
        '{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"h"}',
      ),
      accepted: false,
    },
    {
      name: "access token type",
      token: jws(
        '{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}',
        '{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"i","sid":"s1"}',
      ),
      accepted: false,
    },
    {
      name: "wrong key",
      token: jws(
        '{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}',
        '{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"k","sid":"s1"}',
        { key: otherPair.privateKey },
      ),
      accepted: false,
    },
  ],
  clientId: "app",
  issuer: "https://zitadel.example.com",
  jwks: {
    keys: [
      {
        ...publicMembers(rsaPair.publicKey),
        use: "sig",
        kid: "rsa-1",
        alg: "RS256",
      },
    ],
  },
  now: 1800000000,
} as {
  issuer: string;
  clientId: string;
  now: number;
  jwks: unknown;
  cases: { name: string; token: string; accepted: boolean }[];
};

describe("StartAndFinish", () => {
  it("keeps the internal parts out of the public module", async () => {
    const found = Object.keys(await import("../../src/logout/index.ts"));
    for (const name of ["ZitadelBackChannelReceiver"]) {
      expect(found).not.toContain(name);
    }
  });
  it("clears the cookie also when the metadata cannot be read", async () => {
    const { auth, issuer, request } = await setup();
    issuer.answers.set(
      "/.well-known/openid-configuration",
      () => new Response(null, { status: 500 }),
    );
    const redirect = await auth.logout.start(request, { returnTo: "/bye" });
    expect(redirect.location).toBe("/bye");
    expect(redirect.cookies[0]).toContain("Max-Age=0");
  });

  it("ends the session and sends the user to the server", async () => {
    const { auth, store, session, request } = await setup();
    const redirect = await auth.logout.start(request, { returnTo: "/bye" });
    const location = new URL(redirect.location);
    expect(location.pathname).toBe("/logout");
    expect(location.searchParams.get("post_logout_redirect_uri")).toBe(
      "https://app.example.com/auth/logout/callback",
    );
    await expect(store.read(session.id)).resolves.toBeUndefined();
    expect(redirect.cookies[0]).toContain("Max-Age=0");

    const state = location.searchParams.get("state") as string;
    const cookie = redirect.cookies[1]?.split(";")[0] as string;
    const back = new Request(`https://app.example.com/auth/logout/callback?state=${state}`, {
      headers: { cookie },
    });
    await expect(auth.logout.finish(back)).resolves.toMatchObject({ location: "/bye" });
  });

  it("keeps a dot in the return address", async () => {
    const { auth, request } = await setup();
    const redirect = await auth.logout.start(request, { returnTo: "/bye.html" });
    const state = new URL(redirect.location).searchParams.get("state") as string;
    const cookie = redirect.cookies[1]?.split(";")[0] as string;
    const back = new Request(`https://app.example.com/auth/logout/callback?state=${state}`, {
      headers: { cookie },
    });
    await expect(auth.logout.finish(back)).resolves.toMatchObject({ location: "/bye.html" });
  });

  it("refuses a return with a wrong state", async () => {
    const { auth } = await setup();
    const back = new Request("https://app.example.com/auth/logout/callback?state=x");
    await expect(auth.logout.finish(back)).rejects.toMatchObject({ code: "callback_invalid" });
  });

  it.each([
    ["shorter", (state: string) => state.slice(1)],
    ["longer", (state: string) => `${state}x`],
    ["in another case", (state: string) => state.toUpperCase()],
  ])("refuses a state that is %s", async (_name, change) => {
    const { auth, request } = await setup();
    const redirect = await auth.logout.start(request);
    const state = new URL(redirect.location).searchParams.get("state") as string;
    const cookie = redirect.cookies[1]?.split(";")[0] as string;
    const back = new Request(
      `https://app.example.com/auth/logout/callback?state=${change(state)}`,
      { headers: { cookie } },
    );
    await expect(auth.logout.finish(back)).rejects.toMatchObject({ code: "callback_invalid" });
  });

  it("is refused when the application did not seal it", async () => {
    const { auth } = await setup();
    const back = new Request("https://app.example.com/auth/logout/callback?state=x", {
      headers: { cookie: "__Host-zitadel-logout=x./bye" },
    });
    await expect(auth.logout.finish(back)).rejects.toMatchObject({ code: "callback_invalid" });
  });

  it("sends the ID token and cancels the refresh token", async () => {
    const { auth, issuer, request } = await setup();
    const redirect = await auth.logout.start(request, { revokeTokens: true });
    expect(new URL(redirect.location).searchParams.get("id_token_hint")).toBe("id-token");
    expect(issuer.requests.some((one) => one.url.pathname === "/revoke")).toBe(true);
  });
});

describe("RevocationSkipsAResourceWithoutAToken", () => {
  it("ends the local session also when a token cannot be cancelled", async () => {
    const { auth, issuer, store, session, request } = await setup();
    issuer.answers.set("/revoke", () => new Response(null, { status: 500 }));
    await auth.logout.start(request, { revokeTokens: true });
    await expect(store.read(session.id)).resolves.toBeUndefined();
  });

  it("cancels the tokens of each resource and skips one without a token", async () => {
    const { auth, issuer, store, session, request } = await setup();
    const stored = new ZitadelStoredSession({
      store,
      sealer: new ZitadelSealer(issuer.config().secrets ?? []),
      lifetime: { idleSeconds: 3600, maxSeconds: 86_400 },
      clock: issuer.clock,
    });
    await stored.save(
      session.with({
        tokens: { ...session.tokens, refreshToken: ZitadelRefreshToken.from("refresh") },
        requestedResources: new Map([["https://payroll.example.com" as never, undefined]]),
        resourceTokens: new Map([
          [
            "https://orders.example.com" as never,
            { accessToken: ZitadelAccessToken.from("orders-token"), scopes: [] },
          ],
        ]),
      }),
    );
    await auth.logout.start(request, { revokeTokens: true });
    const revoked = issuer.requests.filter((one) => one.url.pathname === "/revoke");
    expect(revoked.map((one) => one.body.get("token"))).toEqual([
      "refresh",
      "fake-access-token",
      "orders-token",
    ]);
  });
});

describe("StartWithoutSessionAndForeignReturn", () => {
  it("goes to the return page without a session", async () => {
    const { auth } = await setup();
    const redirect = await auth.logout.start(new Request("https://app.example.com/"), {
      returnTo: "/bye",
    });
    expect(redirect).toMatchObject({ location: "/bye", cookies: [] });
  });

  it("does not return to a foreign address", async () => {
    const { auth } = await setup();
    const redirect = await auth.logout.start(new Request("https://app.example.com/"), {
      returnTo: "https://evil.example.com",
    });
    expect(redirect.location).toBe("/");
  });
});

describe("BackChannel", () => {
  it.each(["JWT", "logout+jwt"])("ends the sessions for a token of type %s", async (type) => {
    const { post, store, session } = await setup();
    await expect(post({}, type)).resolves.toMatchObject({ status: 200 });
    await expect(store.read(session.id)).resolves.toBeUndefined();
  });

  it.each([
    ["a nonce", { nonce: "n" }],
    ["no event", { events: {} }],
    ["an event that is no object", { events: { [logoutEvent]: "yes" } }],
    ["an event that is a list", { events: { [logoutEvent]: [] } }],
    ["no jti", { jti: undefined }],
    ["no subject or session", { sid: undefined, sub: undefined }],
    ["another audience", { aud: "x" }],
  ])("refuses a token with %s", async (_name, claims) => {
    const { post, store, session } = await setup();
    await expect(post(claims)).resolves.toMatchObject({ status: 400 });
    await expect(store.read(session.id)).resolves.toBeDefined();
  });

  it.each([
    ["no type", { typ: undefined }, 200],
    ["a type in another case", { typ: "Logout+JWT" }, 200],
    ["a type that is no text", { typ: 5 }, 400],
    ["another type", { typ: "at+jwt" }, 400],
  ])("answers a token with %s", async (_name, header, status) => {
    const { post } = await setup();
    await expect(post({}, "JWT", header)).resolves.toMatchObject({ status });
  });

  it("accepts only one of two equal messages at the same moment", async () => {
    const { post } = await setup();
    const answers = await Promise.all([post({}), post({})]);
    expect(answers.map((answer) => answer.status).sort()).toEqual([200, 400]);
  });

  it("accepts the same message again after a failed delete", async () => {
    const { post, store, session } = await setup();
    vi.spyOn(store, "deleteByServerSession").mockRejectedValueOnce(new Error("down"));
    await expect(post({})).resolves.toMatchObject({ status: 503 });
    await expect(post({})).resolves.toMatchObject({ status: 200 });
    await expect(store.read(session.id)).resolves.toBeUndefined();
  });

  it("refuses a repeated message and another method", async () => {
    const { post, auth } = await setup();
    await post({});
    await expect(post({})).resolves.toMatchObject({ status: 400 });
    const get = new Request("https://app.example.com/auth/backchannel-logout");
    await expect(auth.logout.backChannel().receive(get)).resolves.toMatchObject({ status: 405 });
  });

  it("marks a logout message under the shared replay key", async () => {
    const { post, auth } = await setup();
    const add = vi.spyOn(auth.services.cache, "addIfAbsent");
    await post({});
    expect(add).toHaveBeenCalledWith(
      expect.stringMatching(/^zitadel:replay:logout:[\w-]{43}$/),
      expect.any(Number),
    );
  });

  it("keeps the same message id of two issuers apart", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const cache = new ZitadelMemoryCache({ clock: issuer.clock });
    const first = await setup({ cache, issuer });
    const other = await OtherIssuer.at("https://other.example.com");
    const second = await setup({ cache, issuer: other });
    await expect(first.post({})).resolves.toMatchObject({ status: 200 });
    await expect(second.post({})).resolves.toMatchObject({ status: 200 });
    await expect(first.post({})).resolves.toMatchObject({ status: 400 });
  });

  it("refuses text that is no token", async () => {
    const { auth } = await setup();
    const request = new Request("https://app.example.com/auth/backchannel-logout", {
      method: "POST",
      body: new URLSearchParams({ logout_token: "nonsense" }),
    });
    await expect(auth.logout.backChannel().receive(request)).resolves.toMatchObject({
      status: 400,
    });
  });

  it("refuses a body of more than 1 MiB", async () => {
    const { post, store, session } = await setup();
    await expect(post({ padding: "a".repeat(1024 * 1024) })).resolves.toMatchObject({
      status: 400,
    });
    await expect(store.read(session.id)).resolves.toBeDefined();
  });
});

describe("BackChannelNeedsAnIndex", () => {
  it("has no back channel with the cookie session", async () => {
    const { issuer } = await setup();
    const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch });
    expect(() => auth.logout.backChannel()).toThrow("config_invalid (sessionSource)");
  });
});

describe("LogoutVectors", () => {
  it.each(file.cases)("$name", async ({ token, accepted }) => {
    const clock = { now: () => new Date(file.now * 1000) };
    const metadata = {
      issuer: file.issuer,
      authorization_endpoint: `${file.issuer}/authorize`,
      token_endpoint: `${file.issuer}/token`,
      jwks_uri: `${file.issuer}/keys`,
    };
    const auth = new ZitadelAuth(
      {
        issuer: file.issuer as never,
        clientId: file.clientId as never,
        redirectUrl: "https://app.example.com/auth/callback",
        secrets: [ZitadelSecret.from("s".repeat(32))],
        lifetime: { idleSeconds: 3600, maxSeconds: 3600 },
      },
      {
        clock,
        fetch: async (input) =>
          Response.json(String(new Request(input).url).endsWith("/keys") ? file.jwks : metadata),
        sessionSource: new ZitadelStoredSession({
          store: new ZitadelMemoryStore(),
          sealer: new ZitadelSealer([ZitadelSecret.from("s".repeat(32))]),
          lifetime: { idleSeconds: 3600, maxSeconds: 3600 },
          clock,
        }),
      },
    );
    const response = await auth.logout.backChannel().receive(
      new Request("https://app.example.com/auth/backchannel-logout", {
        method: "POST",
        body: new URLSearchParams({ logout_token: token }),
      }),
    );
    expect(response.status === 200).toBe(accepted);
  });
});

describe("AHostedLogoutClearsTheCookieWhenTheServerIsDown", () => {
  it("goes to the return page", async () => {
    const auth = new ZitadelAuth(
      {
        issuer: "https://id.example.com" as never,
        projectId: ZitadelProjectId.from("abc"),
        projectSecret: ZitadelSecret.from("x"),
        defaultReturnTo: "/bye",
      },
      { fetch: () => Promise.reject(new Error("down")) },
    );
    const redirect = await auth.logout.start(
      new Request("https://app.example.com/auth/logout", {
        method: "POST",
        headers: { cookie: "__Host-zitadel_session_abc=tok" },
      }),
    );
    expect(redirect.location).toBe("/bye");
    expect(redirect.cookies).toEqual([
      "__Host-zitadel_session_abc=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure",
    ]);
  });
});

describe("LogoutOnlyReturnsToThisSite", () => {
  it.each([
    ["/orders?page=2", "/orders?page=2"],
    ["/", "/"],
    ["//evil.example.com", "/"],
    ["/\\evil.example.com", "/"],
    ["/%2F%2Fevil.example.com", "/"],
    ["/%5Cevil.example.com", "/"],
    ["https://evil.example.com/a", "/"],
    ["javascript:alert(1)", "/"],
    ["orders", "/"],
  ])("returns from %s to %s", async (returnTo, location) => {
    const { auth } = await setup();
    const request = new Request("https://app.example.com/logout");
    await expect(auth.logout.start(request, { returnTo })).resolves.toMatchObject({ location });
  });
});
