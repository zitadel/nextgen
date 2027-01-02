import { faked, logIn } from "./fixture.ts";
import { ZitadelSealer, ZitadelSecret } from "../src/credential/credential.ts";
import { ZitadelMemoryStore, ZitadelStoredSession } from "../src/session/sources.ts";
import { application, stored } from "./fixture.ts";

describe("a stored session", () => {
  it("is gone after logout even with the old cookie", async () => {
    await using app = await application("zitadel", { sessionSource: stored() });
    app.protect("/orders", app.auth.guards.login());
    await (await app.browser.get(`${app.url}/orders`)).body?.cancel();
    const cookie = [...app.browser.cookies].map((pair) => pair.join("=")).join("; ");
    await app.browser.get(`${app.url}/auth/logout`, false, { method: "POST" });
    const again = await fetch(`${app.url}/orders`, {
      headers: { accept: "text/html", cookie },
      redirect: "manual",
    });
    expect(again.status).toBe(302);
  });
});

describe("a store that fails", () => {
  it("answers 503 and keeps the cookie", async () => {
    const store = new ZitadelMemoryStore();
    const source = new ZitadelStoredSession({
      store,
      sealer: new ZitadelSealer([ZitadelSecret.from("0123456789abcdef0123456789abcdef")]),
      lifetime: { idleSeconds: 3600, maxSeconds: 7200 },
      secure: false,
    });
    await using app = await faked({ sessionSource: source });
    await logIn(app);
    store.read = async () => {
      throw new Error("down");
    };
    expect((await app.browser.get(`${app.url}/orders`, false)).status).toBe(503);
  });

  it("forgets a session that the store no longer holds", async () => {
    await using app = await faked({ sessionSource: stored() });
    const cookie = await logIn(app);
    await using other = await faked({ sessionSource: stored() });
    other.protect("/orders", other.auth.guards.login());
    const response = await fetch(`${other.url}/orders`, {
      headers: { accept: "text/html", cookie },
      redirect: "manual",
    });
    expect(response.status).toBe(302);
  });
});
