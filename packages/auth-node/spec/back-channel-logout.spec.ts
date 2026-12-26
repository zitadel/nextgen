import { faked, logIn } from "./fixture.ts";
import { application, server, stored } from "./fixture.ts";

// The mock server signs a logout message about the user.
async function logoutToken(): Promise<string> {
  const response = await fetch(`${server}/zitadel/token`, {
    method: "POST",
    body: new URLSearchParams({
      grant_type: "client_credentials",
      scope: "logout",
      client_id: "test-client",
      client_secret: "test-client-secret",
    }),
  });
  return ((await response.json()) as { access_token: string }).access_token;
}

describe("back-channel logout", () => {
  it("ends the stored session", async () => {
    await using app = await application("zitadel", { sessionSource: stored() });
    app.protect("/orders", app.auth.guards.login());
    await (await app.browser.get(`${app.url}/orders`)).body?.cancel();
    const message = new URLSearchParams({ logout_token: await logoutToken() });
    const received = await fetch(`${app.url}/auth/backchannel-logout`, {
      method: "POST",
      body: message,
    });
    expect(received.status).toBe(200);
    const after = await app.browser.get(`${app.url}/orders`, false);
    expect(after.status).toBe(302);
  });
});

describe("a back-channel message that is refused", () => {
  const send = (app: Awaited<ReturnType<typeof faked>>, token: string) =>
    fetch(`${app.url}/auth/backchannel-logout`, {
      method: "POST",
      body: new URLSearchParams({ logout_token: token }),
    });

  async function message(app: Awaited<ReturnType<typeof faked>>) {
    return app.issuer.logoutToken({ userId: "user-1" });
  }

  it("refuses a message that was changed", async () => {
    await using app = await faked({ sessionSource: stored() });
    await logIn(app);
    const response = await send(app, `${await message(app)}x`);
    expect(response.status).toBe(400);
    expect((await app.browser.get(`${app.url}/orders`, false)).status).toBe(200);
  });

  it("refuses an access token as a message", async () => {
    await using app = await faked({ sessionSource: stored() });
    expect((await send(app, await app.issuer.token())).status).toBe(400);
  });

  it("refuses a message that was received before", async () => {
    await using app = await faked({ sessionSource: stored() });
    const token = await message(app);
    expect((await send(app, token)).status).toBe(200);
    expect((await send(app, token)).status).toBe(400);
  });

  it("is not served when sessions cannot be found by user", async () => {
    await using app = await faked();
    expect((await send(app, await message(app))).status).toBe(404);
  });
});
