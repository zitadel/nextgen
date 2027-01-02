import { faked, logIn } from "./fixture.ts";
import { ZitadelFakeIssuer } from "../src/node/fake-issuer.ts";
import { application } from "./fixture.ts";

describe("revocation", () => {
  it("tells the server to drop the token", async () => {
    await using issuer = await ZitadelFakeIssuer.listen();
    await using app = await application(issuer.issuer, {}, { clientId: issuer.config().clientId });
    const token = await app.auth.tokens.service().token();
    await app.auth.tokens.revoke(token);
    expect(issuer.revoked).toContain(token.reveal());
  });
});

describe("revocation at logout", () => {
  async function logOut(app: Awaited<ReturnType<typeof faked>>) {
    app.protect("/bye", {
      name: "bye",
      decide: (request: Request) => app.auth.logout.start(request, { revokeTokens: true }),
    } as never);
    await (await app.browser.get(`${app.url}/bye`, false)).body?.cancel();
  }

  it("revokes the refresh token of the session", async () => {
    await using app = await faked();
    await logIn(app);
    await logOut(app);
    expect(app.issuer.revoked.length).toBeGreaterThan(0);
  });

  it("revokes the tokens at the logout route", async () => {
    await using app = await faked();
    await logIn(app);
    await (
      await app.browser.get(`${app.url}/auth/logout`, false, { method: "POST" })
    ).body?.cancel();
    expect(app.issuer.revoked.length).toBeGreaterThan(0);
  });

  it("ends the session although the token could not be revoked", async () => {
    await using app = await faked();
    await logIn(app);
    app.issuer.answers.set("/revoke", () => new Response(null, { status: 503 }));
    await logOut(app);
    expect((await app.browser.get(`${app.url}/orders`, false)).status).toBe(302);
  });

  it("fails when the server refuses to revoke", async () => {
    await using app = await faked();
    const token = await app.auth.tokens.service().token();
    app.issuer.answers.set("/revoke", () =>
      Response.json({ error: "unsupported_token_type" }, { status: 400 }),
    );
    await expect(app.auth.tokens.revoke(token)).rejects.toMatchObject({ code: "server_refused" });
  });
});
