import { ZitadelLoopbackLogin } from "../src/node/loopback-login.ts";
import { application } from "./fixture.ts";

describe("a login of a command-line tool", () => {
  it("fails when no browser opens", async () => {
    await using app = await application("zitadel");
    const login = new ZitadelLoopbackLogin(app.auth.login).login({
      open: () => {
        throw new Error("no browser");
      },
    });
    await expect(login).rejects.toMatchObject({ code: "login_refused" });
  });
});

describe("a login of a command-line tool that is refused", () => {
  it("reports a login that the server refused", async () => {
    await using app = await application("zitadel");
    const login = new ZitadelLoopbackLogin(app.auth.login).login({
      open: (address) => {
        const asked = new URL(address);
        const back = new URL(asked.searchParams.get("redirect_uri") as string);
        back.searchParams.set("error", "access_denied");
        back.searchParams.set("state", asked.searchParams.get("state") as string);
        void fetch(back).then((response) => response.body?.cancel());
      },
    });
    await expect(login).rejects.toMatchObject({ code: "login_refused" });
  });
});
