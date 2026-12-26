import { ZitadelAction } from "../src/permission/permission.ts";
import { ZitadelAuthZenDecider } from "../src/authzen/authzen.ts";
import { faked, logIn } from "./fixture.ts";
import { ZitadelRole } from "../src/identifier/identifiers.ts";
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

describe("a decision point that cannot answer", () => {
  it("allows nothing", async () => {
    await using app = await faked();
    const decider = new ZitadelAuthZenDecider(app.auth, { endpoint: "http://127.0.0.1:1" });
    const question = {
      subject: { type: "identity", id: "ada" },
      action: "read",
      resource: { type: "doc", id: "1" },
      context: {},
    };
    await expect(decider.evaluate([question])).rejects.toMatchObject({
      code: "server_unavailable",
    });
  });

  it("refuses an action without a decision point", async () => {
    await using app = await faked();
    const cookie = await logIn(app);
    const session = await app.auth.sessions.load(new Request(app.url, { headers: { cookie } }));
    expect(app.auth.canAnswer(ZitadelAction.from("read"))).toBe(false);
    expect(session).toBeDefined();
  });
});
