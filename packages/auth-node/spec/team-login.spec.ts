import { application } from "./fixture.ts";

describe("a login for a team", () => {
  it("gives a session of that team", async () => {
    await using app = await application("zitadel");
    app.protect("/orders", app.auth.guards.login());
    await (
      await app.browser.get(`${app.url}/auth/login?team=acme&return_to=/orders`)
    ).body?.cancel();
    await expect((await app.browser.get(`${app.url}/orders`)).text()).resolves.toBe("ada");
  });

  it("is refused when the server answers for another team", async () => {
    await using app = await application("zitadel");
    const response = await app.browser.get(`${app.url}/auth/login?team=other`);
    expect(response.status).toBeGreaterThanOrEqual(400);
  });
});

describe("a login without a team", () => {
  it("asks for no team when none is named", async () => {
    await using app = await application("zitadel");
    const response = await app.browser.get(`${app.url}/auth/login`, false);
    expect(response.headers.get("location")).not.toContain("org%3Aid");
  });
});
