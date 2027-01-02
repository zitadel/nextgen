import { ZitadelFakeIssuer } from "../src/node/fake-issuer.ts";
import { application } from "./fixture.ts";

describe("a refusal of the server", () => {
  it("does not log the user in", async () => {
    await using issuer = await ZitadelFakeIssuer.listen();
    issuer.answers.set("/token", () => Response.json({ error: "invalid_grant" }, { status: 400 }));
    await using app = await application(issuer.issuer, {}, { clientId: issuer.config().clientId });
    app.protect("/orders", app.auth.guards.login());
    const response = await app.browser.get(`${app.url}/orders`);
    expect(response.status).toBeGreaterThanOrEqual(400);
    expect([...app.browser.cookies.keys()].join()).not.toContain("session");
  });
});
