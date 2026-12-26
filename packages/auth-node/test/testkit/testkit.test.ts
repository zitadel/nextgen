import { ZitadelAuth } from "../../src/auth.ts";
import { ZitadelRole, ZitadelScope } from "../../src/identifier/identifiers.ts";
import { ZitadelJwt } from "../../src/jose/jose.ts";
import {
  fakeOpaqueToken,
  fakeUser,
  ZitadelFakeIssuer,
  ZitadelFixedClock,
  ZitadelFakeUser,
  ZitadelFixedRandom,
  ZitadelScriptedTransport,
} from "../../src/testkit/testkit.ts";

describe("testkit", () => {
  it("moves the clock", () => {
    const clock = new ZitadelFixedClock(new Date(0));
    clock.advance(5);
    expect(clock.now().getTime()).toBe(5000);
  });

  it("makes a user and an opaque token", () => {
    expect(fakeUser().accessToken().reveal()).toBe("fake-access-token");
    expect(ZitadelJwt.looksLike(fakeOpaqueToken().reveal())).toBe(false);
  });

  it("gives a fake user a session and a token", async () => {
    const ada = ZitadelFakeUser.named("ada")
      .withRole(ZitadelRole.from("admin"))
      .withScope(ZitadelScope.from("s"));
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
    const session = await auth.sessions.load(
      await ada.inTeam("t" as never).request("GET", "/", issuer.clock),
    );
    expect(session?.userId).toBe("ada");
    const token = await issuer.token(ada.asService(), { audience: "a" });
    expect(ZitadelJwt.peek(token)).toMatchObject({
      sub: "ada",
      client_id: "ada",
      aud: ["a"],
      scope: "s",
    });
  });

  it("breaks the next calls and repeats known bytes", async () => {
    const transport = new ZitadelScriptedTransport(async () => new Response());
    transport.failNext(1);
    await expect(transport.fetch("https://a.example")).rejects.toThrow("scripted");
    await expect(transport.fetch("https://a.example")).resolves.toBeDefined();
    const bytes = new Uint8Array(3);
    new ZitadelFixedRandom(new Uint8Array([1, 2])).getRandomValues(bytes);
    expect(bytes).toEqual(new Uint8Array([1, 2, 1]));
  });

  it("signs tokens that its own keys verify", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const jwt = new ZitadelJwt({ clock: issuer.clock });
    await expect(
      jwt.verify(await issuer.token(), () => [issuer.publicKey()]),
    ).resolves.toMatchObject({
      iss: issuer.issuer,
    });
    const response = await issuer.fetch(`${issuer.issuer}/nothing`);
    expect(response.status).toBe(404);
  });
});

describe("ZitadelFakeIssuer tokens and endpoints", () => {
  async function post(issuer: ZitadelFakeIssuer, path: string, form: Record<string, string>) {
    return issuer.fetch(`${issuer.issuer}${path}`, {
      method: "POST",
      body: new URLSearchParams(form),
    });
  }

  it("gives a service token for the client credentials grant", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const answer = await post(issuer, "/token", {
      grant_type: "client_credentials",
      resource: "https://api.example.com",
    });
    await expect(answer.json()).resolves.toMatchObject({ expires_in: 300 });
  });

  it("records revoked tokens", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    await post(issuer, "/revoke", { token: "one" });
    expect(issuer.revoked).toEqual(["one"]);
  });

  it("sends a browser back with a code", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const answer = await issuer.fetch(
      `${issuer.issuer}/authorize?redirect_uri=https://app.example.com/cb&state=s`,
    );
    const back = new URL(answer.headers.get("location") as string);
    expect(back.searchParams.get("state")).toBe("s");
    expect(back.searchParams.get("code")).toBeTruthy();
  });

  it("builds a logout token for a user that logged in", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    issuer.logIn(ZitadelFakeUser.named("grace").withMfa());
    expect(issuer.claims).toMatchObject({ sub: "grace", amr: ["mfa"] });
    const [, payload] = (await issuer.logoutToken({ userId: "grace" })).split(".");
    expect(JSON.parse(atob(payload as string))).toMatchObject({ sub: "grace" });
  });
});

describe("introspection of the fake server", () => {
  it("does not accept a token that it did not sign", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const response = await issuer.fetch(`${issuer.issuer}/introspect`, {
      method: "POST",
      body: new URLSearchParams({ token: "nonsense" }),
    });
    await expect(response.json()).resolves.toEqual({ active: false });
  });
});
