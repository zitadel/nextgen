import { ZitadelTeamId } from "../src/identifier/identifiers.ts";
import { application, stored } from "./fixture.ts";

describe("a change of the team", () => {
  it("needs a new login for another team", async () => {
    await using app = await application("zitadel", { sessionSource: stored() });
    app.protect("/orders", app.auth.guards.login());
    await (await app.browser.get(`${app.url}/orders`)).body?.cancel();
    const cookie = [...app.browser.cookies].map((pair) => pair.join("=")).join("; ");
    const session = await app.auth.sessions.load(new Request(app.url, { headers: { cookie } }));
    if (session === undefined) {
      throw new Error("no session");
    }
    await expect(app.auth.sessions.switchTeam(session, ZitadelTeamId.from("acme"))).resolves.toBe(
      session,
    );
    await expect(
      app.auth.sessions.switchTeam(session, ZitadelTeamId.from("other")),
    ).rejects.toMatchObject({ code: "login_required" });
  });
});
