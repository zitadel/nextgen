import { application } from "./fixture.ts";

describe("a cookie session", () => {
  it("writes the renewed tokens back to the cookie", async () => {
    await using app = await application("short");
    app.protect("/orders", app.auth.guards.login());
    await (await app.browser.get(`${app.url}/orders`)).body?.cancel();
    const before = JSON.stringify([...app.browser.cookies]);
    await (await app.browser.get(`${app.url}/orders`)).body?.cancel();
    expect(JSON.stringify([...app.browser.cookies])).not.toBe(before);
  });
});
