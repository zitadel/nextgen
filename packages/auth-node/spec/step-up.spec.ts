import { ZitadelResourceUrl } from "../src/identifier/identifiers.ts";
import { api, application } from "./fixture.ts";

describe("step-up", () => {
  it("lets a fresh enough login in", async () => {
    await using app = await application("zitadel");
    app.protect("/safe", app.auth.guards.stepUp({ maxAgeSeconds: 600 }));
    expect((await app.browser.get(`${app.url}/safe`)).status).toBe(200);
  });

  it("sends a login that is too old to the login page", async () => {
    let offset = 0;
    await using app = await application("zitadel", {
      clock: { now: () => new Date(Date.now() + offset) },
    });
    app.protect("/safe", app.auth.guards.stepUp({ maxAgeSeconds: 60 }));
    app.protect("/", app.auth.guards.login());
    await app.browser.get(`${app.url}/`);
    offset = 180_000;
    const response = await app.browser.get(`${app.url}/safe`, false);
    expect(response.headers.get("location")).toContain("max_age=60");
  });

  it("asks an API caller for a stronger login", async () => {
    await using app = await application("zitadel");
    const resource = app.auth.resource(ZitadelResourceUrl.from(api));
    app.protect("/api", app.auth.guards.stepUp({ mfa: true }, resource.guard()));
    const token = await app.auth.tokens.service({ resource: ZitadelResourceUrl.from(api) }).token();
    const response = await fetch(`${app.url}/api`, {
      headers: { authorization: `Bearer ${token.reveal()}` },
    });
    expect(response.headers.get("www-authenticate")).toContain("insufficient_user_authentication");
  });
});

describe("a step-up that the server does not meet", () => {
  it("refuses a password login where two factors are asked", async () => {
    await using app = await application("zitadel");
    app.protect("/safe", app.auth.guards.stepUp({ mfa: true }));
    // The server logs in with a password only, whatever was asked.
    const response = await app.browser.get(`${app.url}/safe`);
    expect(response.status).toBeGreaterThanOrEqual(400);
  });
});
