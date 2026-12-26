import { faked } from "./fixture.ts";
import { ZitadelResourceUrl } from "../src/identifier/identifiers.ts";
import { api, application } from "./fixture.ts";

describe("local token checks", () => {
  it("accepts a token for this API and refuses one for another", async () => {
    await using app = await application("zitadel");
    const token = await app.auth.tokens.service({ resource: ZitadelResourceUrl.from(api) }).token();
    app.protect(
      "/mine",
      app.auth.resource(ZitadelResourceUrl.from(api), { callers: ["user", "service"] }).guard(),
    );
    app.protect(
      "/other",
      app.auth
        .resource(ZitadelResourceUrl.from("https://other.example.com"), {
          callers: ["user", "service"],
        })
        .guard(),
    );
    const headers = { authorization: `Bearer ${token.reveal()}` };
    expect((await fetch(`${app.url}/mine`, { headers })).status).toBe(200);
    expect((await fetch(`${app.url}/other`, { headers })).status).toBe(401);
  });
});

describe("a token that a local check refuses", () => {
  async function call(change: (token: string) => string, claims = {}) {
    await using app = await faked();
    app.protect("/api", app.auth.resource(ZitadelResourceUrl.from(api)).guard());
    const token = change(await app.issuer.token({ aud: api, ...claims }));
    const response = await fetch(`${app.url}/api`, {
      headers: { authorization: `Bearer ${token}` },
    });
    await response.body?.cancel();
    return response.status;
  }

  it("accepts an unchanged token", async () => {
    await expect(call((token) => token)).resolves.toBe(200);
  });

  it("refuses a changed token", async () => {
    await expect(call((token) => `${token}x`)).resolves.toBe(401);
  });

  it("refuses an expired token", async () => {
    await expect(call((token) => token, { exp: 1_000_000 })).resolves.toBe(401);
  });

  it("refuses a token in the address", async () => {
    await using app = await faked();
    app.protect("/api", app.auth.resource(ZitadelResourceUrl.from(api)).guard());
    const token = await app.issuer.token({ aud: api });
    const response = await fetch(`${app.url}/api?access_token=${token}`);
    expect(response.status).toBeGreaterThanOrEqual(400);
  });
});
