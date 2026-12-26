import { ZitadelAction } from "../src/permission/permission.ts";
import { ZitadelAuth } from "../src/auth.ts";
import { ZitadelHostedSession } from "../src/session/hosted.ts";
import { ZitadelSecret } from "../src/credential/credential.ts";
import { ZitadelRole } from "../src/identifier/identifiers.ts";
import { fakeUser, ZitadelFakeIssuer } from "../src/testkit/testkit.ts";

describe("ZitadelAuth", () => {
  it("makes no call when it is built", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    new ZitadelAuth(issuer.config(), { fetch: issuer.fetch });
    expect(issuer.requests).toHaveLength(0);
  });

  it("reads metadata and keys when asked", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    await new ZitadelAuth(issuer.config(), { fetch: issuer.fetch }).ready();
    expect(issuer.requests.map((one) => one.url.pathname)).toEqual([
      "/.well-known/openid-configuration",
      "/keys",
    ]);
  });

  it("refuses a secret and a credential together", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const credential = { authenticate: async (request: never) => request };
    const config = issuer.config({ clientSecret: ZitadelSecret.from("s") });
    expect(() => new ZitadelAuth(config, { credential })).toThrow("config_invalid");
  });

  it.each([
    { issuer: "https://other.example", tokenEndpoint: "https://a/t", keysUrl: "https://a/k" },
    { issuer: "https://issuer.example.com", tokenEndpoint: "https://a/t" },
  ])("refuses the hand written metadata %j", async (serverMetadata) => {
    const issuer = await ZitadelFakeIssuer.create();
    expect(() => new ZitadelAuth(issuer.config(), { serverMetadata })).toThrow("serverMetadata");
  });

  it("works as an API without web settings", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const config = issuer.config({
      redirectUrl: undefined,
      secrets: undefined,
      lifetime: undefined,
    });
    const auth = new ZitadelAuth(config);
    expect(() => auth.logout).toThrow("config_invalid (redirectUrl)");
    await expect(auth.login.start()).rejects.toThrow("config_invalid (redirectUrl)");
    expect(auth.resource("https://a.example" as never)).toBeDefined();
  });

  it("answers a question about a role", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config());
    const session = fakeUser({
      team: "t" as never,
      claims: {
        "urn:zitadel:iam:user:resourceowner:id": "t",
        "urn:zitadel:iam:org:project:roles": { admin: { t: "x" } },
      },
    });
    const principal = session.principal(auth.dialect);
    await expect(auth.can(principal, ZitadelRole.from("admin"))).resolves.toMatchObject({
      allowed: true,
    });
    await expect(auth.can(principal, ZitadelRole.from("other"))).resolves.toMatchObject({
      allowed: false,
    });
  });
});

describe("ZitadelAuth with a hosted session", () => {
  it("serves the reserved path and has no login route", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const seen: string[] = [];
    const sessionSource = new ZitadelHostedSession({
      projectId: "proj-1" as never,
      projectSecret: ZitadelSecret.from("p".repeat(32)),
      fetch: (input) => {
        seen.push(String(input));
        return Promise.resolve(new Response("ok"));
      },
    });
    const routes = new ZitadelAuth(issuer.config(), {
      sessionSource,
      fetch: issuer.fetch,
    }).routes();
    const app = "https://app.example.com";
    expect((await routes(new Request(`${app}/__nextgen/api/v1/x`))).status).toBe(200);
    expect((await routes(new Request(`${app}/auth/login`))).status).toBe(404);
    expect(seen).toEqual([`${issuer.issuer}/api/v1/x`]);
  });

  it("logs out without a call to the end session endpoint", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const sessionSource = new ZitadelHostedSession({
      projectId: "proj-1" as never,
      projectSecret: ZitadelSecret.from("p".repeat(32)),
      fetch: (input, init) => {
        const request = new Request(input, init);
        return Promise.resolve(
          request.url.endsWith("/csrf")
            ? Response.json({ csrf_token: "c" })
            : Response.json({ session_id: "s", project_id: "proj-1", user_id: "u" }),
        );
      },
    });
    const auth = new ZitadelAuth(issuer.config(), { sessionSource, fetch: issuer.fetch });
    const request = new Request("https://app.example.com/auth/logout", {
      headers: { cookie: "__Host-zitadel_session_proj-1=t" },
    });
    await expect(auth.logout.start(request)).resolves.toMatchObject({ location: "/" });
  });
});

describe("canAll", () => {
  it("answers one question for each object, in order", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), {
      fetch: issuer.fetch,
      clock: issuer.clock,
      decider: {
        decide: async (questions) =>
          questions.map(({ object }) => ({ allowed: object?.id === "a" })),
      },
    });
    const objects = [
      { type: "doc", id: "a" },
      { type: "doc", id: "b" },
    ] as never;
    const answers = await auth.canAll(
      fakeUser({ clock: issuer.clock }).principal(auth.dialect),
      ZitadelAction.from("view"),
      objects,
    );
    expect(answers.map((answer) => answer.allowed)).toEqual([true, false]);
  });
});
