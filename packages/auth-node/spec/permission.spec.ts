import { ZitadelAction } from "../src/permission/permission.ts";
import { faked, logIn } from "./fixture.ts";
import { ZitadelRole } from "../src/identifier/identifier.ts";
import { application } from "./fixture.ts";

describe("permissions", () => {
  it.each([
    ["admin", 200],
    ["owner", 403],
  ])("answers a user with the role %s with %i", async (role, status) => {
    await using app = await application("zitadel");
    app.protect("/orders", app.auth.guards.role(ZitadelRole.from(role)));
    const response = await app.browser.get(`${app.url}/orders`);
    expect(response.status).toBe(status);
  });
});

describe("a decider that is not set", () => {
  it("refuses an action without a decider", async () => {
    await using app = await faked();
    const cookie = await logIn(app);
    const session = await app.auth.sessions.load(new Request(app.url, { headers: { cookie } }));
    expect(app.auth.canAnswer(ZitadelAction.from("read"))).toBe(false);
    expect(session).toBeDefined();
  });
});
