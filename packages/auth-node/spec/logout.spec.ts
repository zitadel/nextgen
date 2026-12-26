import { faked, logIn } from "./fixture.ts";
import { application, server } from "./fixture.ts";

describe("logout", () => {
  it("ends the session in the application and at the server", async () => {
    await using app = await application("zitadel");
    app.protect("/orders", app.auth.guards.login());
    await app.browser.get(`${app.url}/orders`);
    const response = await app.browser.get(`${app.url}/auth/logout`, false, { method: "POST" });
    expect(response.headers.get("location")).toContain(`${server}/zitadel/endsession?`);
    const after = await app.browser.get(`${app.url}/orders`, false);
    expect(after.status).toBe(302);
  });
});

describe("a logout that is refused", () => {
  it("refuses a logout by a link", async () => {
    await using app = await faked();
    await logIn(app);
    await (await app.browser.get(`${app.url}/auth/logout`, false)).body?.cancel();
    expect((await app.browser.get(`${app.url}/orders`, false)).status).toBe(200);
  });

  it("refuses an answer that no logout of the browser started", async () => {
    await using app = await faked();
    const response = await fetch(`${app.url}/auth/logout/callback?state=unknown`, {
      redirect: "manual",
    });
    expect(response.status).toBeGreaterThanOrEqual(400);
  });
});
