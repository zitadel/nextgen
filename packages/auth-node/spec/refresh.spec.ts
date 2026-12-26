import { cookies, faked, logIn } from "./fixture.ts";
import { application } from "./fixture.ts";

describe("renewal", () => {
  it("renews once for parallel requests", async () => {
    let renewals = 0;
    await using app = await application("short", {
      fetch: async (input, init) => {
        const request = new Request(input, init);
        if (request.method === "POST") {
          const body = new URLSearchParams(await request.clone().text());
          renewals += body.get("grant_type") === "refresh_token" ? 1 : 0;
        }
        return fetch(request);
      },
    });
    app.protect("/orders", app.auth.guards.login());
    await (await app.browser.get(`${app.url}/orders`)).body?.cancel();
    renewals = 0;
    const all = await Promise.all(
      Array.from({ length: 5 }, () => app.browser.get(`${app.url}/orders`)),
    );
    expect(all.map((response) => response.status)).toEqual([200, 200, 200, 200, 200]);
    expect(renewals).toBe(1);
  });
});

const refused = () => Response.json({ error: "invalid_grant" }, { status: 400 });
const outage = () => new Response(null, { status: 503 });

describe("renewal that fails", () => {
  it("renews a token that is due", async () => {
    await using app = await faked();
    await logIn(app);
    const before = cookies(app);
    app.issuer.clock.advance(280);
    expect((await app.browser.get(`${app.url}/orders`)).status).toBe(200);
    expect(cookies(app)).not.toBe(before);
  });

  it("keeps a token that is not due", async () => {
    await using app = await faked();
    await logIn(app);
    const before = cookies(app);
    await (await app.browser.get(`${app.url}/orders`)).body?.cancel();
    expect(cookies(app)).toBe(before);
  });

  it("keeps the session when the server cannot be reached", async () => {
    await using app = await faked();
    await logIn(app);
    app.issuer.clock.advance(280);
    app.issuer.answers.set("/token", outage);
    expect((await app.browser.get(`${app.url}/orders`, false)).status).toBe(200);
  });

  it("answers 503 during an outage after the token expired", async () => {
    await using app = await faked();
    await logIn(app);
    app.issuer.clock.advance(301);
    app.issuer.answers.set("/token", outage);
    const response = await app.browser.get(`${app.url}/orders`, false);
    expect(response.status).toBe(503);
    expect(cookies(app)).toContain("session");
  });

  it("keeps a cookie session while its refused token still lasts", async () => {
    await using app = await faked();
    await logIn(app);
    app.issuer.clock.advance(280);
    app.issuer.answers.set("/token", refused);
    expect((await app.browser.get(`${app.url}/orders`, false)).status).toBe(200);
  });

  it("asks to try again in the minute after a refused token expired", async () => {
    await using app = await faked();
    await logIn(app);
    app.issuer.clock.advance(301);
    app.issuer.answers.set("/token", refused);
    expect((await app.browser.get(`${app.url}/orders`, false)).status).toBe(503);
  });

  it("ends a cookie session that cannot be renewed a minute after its token expired", async () => {
    await using app = await faked();
    await logIn(app);
    app.issuer.clock.advance(400);
    app.issuer.answers.set("/token", refused);
    expect((await app.browser.get(`${app.url}/orders`, false)).status).toBe(302);
  });
});
