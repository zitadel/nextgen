import { ZitadelJwt } from "../../src/jose/jose.ts";
import { ZitadelFakeUser, ZitadelScriptedTransport } from "../../src/testkit/fakes.ts";
import { ZitadelFakeIssuer } from "../../src/testkit/issuer.ts";

async function post(issuer: ZitadelFakeIssuer, path: string, form: Record<string, string>) {
  return issuer.fetch(`${issuer.issuer}${path}`, {
    method: "POST",
    body: new URLSearchParams(form),
  });
}

describe("FakeIssuerSignsTokens", () => {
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

  it("gives a service token for the client credentials grant", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const answer = await post(issuer, "/token", {
      grant_type: "client_credentials",
      resource: "https://api.example.com",
    });
    await expect(answer.json()).resolves.toMatchObject({ expires_in: 300 });
  });

  it("builds a logout token for a user that logged in", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    issuer.logIn(ZitadelFakeUser.named("grace").withMfa());
    expect(issuer.claims).toMatchObject({ sub: "grace", amr: ["mfa"] });
    const [, payload] = (await issuer.logoutToken({ userId: "grace" })).split(".");
    expect(JSON.parse(atob(payload as string))).toMatchObject({ sub: "grace" });
  });

  it("signs user service and logout tokens", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const tokens = [
      [await issuer.token(ZitadelFakeUser.named("ada"), { audience: "a" }), "sub", "ada"],
      [await issuer.serviceToken("job", "https://api.example.com"), "sub", "job"],
      [await issuer.logoutToken({ userId: "ada", sessionId: "sid" }), "sid", "sid"],
    ] as const;
    for (const [token, claim, want] of tokens) {
      expect(ZitadelJwt.peek(token)).toMatchObject({ [claim]: want, iss: issuer.issuer });
    }
  });
});

describe("TransportAndIssuer", () => {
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

  it("does not accept a token that it did not sign", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const response = await issuer.fetch(`${issuer.issuer}/introspect`, {
      method: "POST",
      body: new URLSearchParams({ token: "nonsense" }),
    });
    await expect(response.json()).resolves.toEqual({ active: false });
  });

  it("answers through a broken transport", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const transport = new ZitadelScriptedTransport(issuer.fetch);
    transport.failNext(1);
    const address = `${issuer.issuer}/.well-known/openid-configuration`;
    await expect(transport.fetch(address)).rejects.toThrow("scripted");
    expect((await transport.fetch(address)).status).toBe(200);
  });
});

describe("TheFakeLoginRedirectsOnlyToSafeAddresses", () => {
  it.each([
    ["https://app.example.com/auth/callback", 302],
    ["http://localhost:3000/auth/callback", 302],
    ["http://evil.example.com/", 400],
    ["//evil.example.com", 400],
    ["javascript:alert(1)", 400],
    ["https://a@app.example.com/", 400],
    ["https://app.example.com/#x", 400],
    ["/relative", 400],
  ])("answers %s with %d", async (redirect, status) => {
    const issuer = await ZitadelFakeIssuer.create();
    const query = new URLSearchParams({ client_id: issuer.clientId, redirect_uri: redirect });
    const response = await issuer.fetch(`${issuer.issuer}/authorize?${query}`);
    expect(response.status).toBe(status);
  });
});
