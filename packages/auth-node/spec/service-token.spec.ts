import { faked } from "./fixture.ts";
import { ZitadelResourceUrl } from "../src/identifier/identifier.ts";
import { api, application } from "./fixture.ts";

describe("a job", () => {
  it("gets a token without a user and can revoke it", async () => {
    await using app = await application("zitadel");
    const source = app.auth.tokens.service({ resource: ZitadelResourceUrl.from(api) });
    const token = await source.token();
    expect(token.reveal()).not.toBe("");
    await expect(app.auth.tokens.revoke(token)).resolves.toBeUndefined();
  });

  it("revokes a token without a user", async () => {
    await using app = await application("zitadel");
    const token = await app.auth.tokens.service({ resource: ZitadelResourceUrl.from(api) }).token();
    await expect(app.auth.tokens.revoke(token)).resolves.toBeUndefined();
  });
});

describe("a job and its token", () => {
  const requests = (app: Awaited<ReturnType<typeof faked>>) =>
    app.issuer.requests.filter((one) => one.url.pathname === "/token").length;

  it("reuses the token while it lasts", async () => {
    await using app = await faked();
    await app.auth.tokens.service().token();
    await app.auth.tokens.service().token();
    expect(requests(app)).toBe(1);
  });

  it("gets a new token before the old one expires", async () => {
    await using app = await faked();
    await app.auth.tokens.service().token();
    app.issuer.clock.advance(280);
    await app.auth.tokens.service().token();
    expect(requests(app)).toBe(2);
  });

  it("fails when the server cannot be reached", async () => {
    await using app = await faked();
    app.issuer.answers.set("/token", () => new Response(null, { status: 503 }));
    await expect(app.auth.tokens.service().token()).rejects.toMatchObject({ temporary: true });
  });

  it("passes on the refusal of a client that proves nothing", async () => {
    await using app = await faked();
    app.issuer.answers.set("/token", () =>
      Response.json({ error: "invalid_client" }, { status: 401 }),
    );
    await expect(app.auth.tokens.service().token()).rejects.toMatchObject({
      serverError: "invalid_client",
    });
  });
});
