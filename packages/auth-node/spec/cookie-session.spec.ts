import { cookies, faked, logIn } from "./fixture.ts";
import { application, stored } from "./fixture.ts";

describe("sessions", () => {
  it("renews an expiring token", async () => {
    await using app = await application("short");
    app.protect("/orders", app.auth.guards.login());
    const first = await app.browser.get(`${app.url}/orders`);
    const second = await app.browser.get(`${app.url}/orders`);
    await expect(second.text()).resolves.toBe("ada");
    expect(second.headers.get("x-token")).not.toBe(first.headers.get("x-token"));
  });

  it("keeps the tokens of a stored session on the server", async () => {
    await using app = await application("zitadel", { sessionSource: stored() });
    app.protect("/orders", app.auth.guards.login());
    await (await app.browser.get(`${app.url}/orders`)).body?.cancel();
    const second = await app.browser.get(`${app.url}/orders`);
    await expect(second.text()).resolves.toBe("ada");
    const session = [...app.browser.cookies].filter(([name]) => !name.includes("attempt"));
    expect(session).toHaveLength(1);
    expect(session[0]?.[1].length).toBeLessThan(200);
  });
});

describe("the limits of a session", () => {
  const status = async (app: Awaited<ReturnType<typeof faked>>) =>
    (await app.browser.get(`${app.url}/orders`, false)).status;

  it("ends after the idle limit", async () => {
    await using app = await faked();
    await logIn(app);
    app.issuer.clock.advance(3601);
    expect(await status(app)).toBe(302);
  });

  it("ends after its maximum life although it was used", async () => {
    await using app = await faked();
    await logIn(app);
    for (const _ of [1, 2, 3]) {
      app.issuer.clock.advance(3000);
      await status(app);
    }
    expect(await status(app)).toBe(302);
    expect(cookies(app)).not.toContain("zitadel_session=");
  });
});
