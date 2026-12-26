import { readFileSync } from "node:fs";
import { ZitadelSecret } from "../../src/credential/credential.ts";
import { ZitadelAccessToken, ZitadelIdToken } from "../../src/credential/credential.ts";
import { ZitadelAuth } from "../../src/auth.ts";
import { ZitadelSealer } from "../../src/credential/credential.ts";
import { ZitadelMemoryStore, ZitadelStoredSession } from "../../src/session/session.ts";
import { fakeUser, ZitadelFakeIssuer } from "../../src/testkit/testkit.ts";

async function setup() {
  const issuer = await ZitadelFakeIssuer.create();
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
  const post = async (claims: Record<string, unknown>, type = "JWT") => {
    const token = await issuer.token(
      {
        aud: issuer.clientId,
        sid: "server-session-1",
        jti: "1",
        events: { "http://schemas.openid.net/event/backchannel-logout": {} },
        ...claims,
      },
      { typ: type },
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

describe("ZitadelLogout", () => {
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

  it("goes to the return page without a session", async () => {
    const { auth } = await setup();
    const redirect = await auth.logout.start(new Request("https://app.example.com/"), {
      returnTo: "/bye",
    });
    expect(redirect).toMatchObject({ location: "/bye", cookies: [] });
  });

  it("ends the local session also when a token cannot be cancelled", async () => {
    const { auth, issuer, store, session, request } = await setup();
    issuer.answers.set("/revoke", () => new Response(null, { status: 500 }));
    await auth.logout.start(request, { revokeTokens: true });
    await expect(store.read(session.id)).resolves.toBeUndefined();
  });

  it("has no back channel with the cookie session", async () => {
    const { issuer } = await setup();
    const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch });
    expect(() => auth.logout.backChannel()).toThrow("config_invalid (sessionSource)");
  });
});

describe("ZitadelBackChannelReceiver", () => {
  it.each(["JWT", "logout+jwt"])("ends the sessions for a token of type %s", async (type) => {
    const { post, store, session } = await setup();
    await expect(post({}, type)).resolves.toMatchObject({ status: 200 });
    await expect(store.read(session.id)).resolves.toBeUndefined();
  });

  it.each([
    ["a nonce", { nonce: "n" }],
    ["no event", { events: {} }],
    ["no jti", { jti: undefined }],
    ["no subject or session", { sid: undefined, sub: undefined }],
    ["another audience", { aud: "x" }],
  ])("refuses a token with %s", async (_name, claims) => {
    const { post, store, session } = await setup();
    await expect(post(claims)).resolves.toMatchObject({ status: 400 });
    await expect(store.read(session.id)).resolves.toBeDefined();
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
});

describe("the stored marks and state", () => {
  it("marks a logout message under the shared replay key", async () => {
    const { post, auth } = await setup();
    const put = vi.spyOn(auth.services.cache, "put");
    await post({});
    expect(put).toHaveBeenCalledWith(
      expect.stringMatching(/^zitadel:replay:logout:[\w-]{43}$/),
      "used",
      expect.any(Number),
    );
  });
});

describe("the state cookie of a logout", () => {
  it("is refused when the application did not seal it", async () => {
    const { auth } = await setup();
    const back = new Request("https://app.example.com/auth/logout/callback?state=x", {
      headers: { cookie: "__Host-zitadel-logout=x./bye" },
    });
    await expect(auth.logout.finish(back)).rejects.toMatchObject({ code: "callback_invalid" });
  });
});

const vectors = <T>(name: string): T =>
  JSON.parse(
    readFileSync(new URL(`../../../auth-testdata/vectors/${name}.json`, import.meta.url), "utf8"),
  ) as T;

describe("the shared logout vectors", () => {
  const file = vectors<{
    issuer: string;
    clientId: string;
    now: number;
    jwks: unknown;
    cases: { name: string; token: string; accepted: boolean }[];
  }>("logout");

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
