import { cookies, faked, logIn } from "./fixture.ts";
import { ZitadelLoopbackLogin } from "../src/node/loopback-login.ts";
import { application } from "./fixture.ts";

describe("login", () => {
  it("logs a user without a session in", async () => {
    await using app = await application("zitadel");
    app.protect("/orders", app.auth.guards.login());
    const response = await app.browser.get(`${app.url}/orders`);
    expect(response.status).toBe(200);
    await expect(response.text()).resolves.toBe("ada");
    expect(new URL(response.url).pathname).toBe("/orders");
  });

  it("logs a command-line tool in", async () => {
    await using app = await application("zitadel");
    const tokens = await new ZitadelLoopbackLogin(app.auth.login).login({
      open: (address) => {
        void fetch(address).then((response) => response.body?.cancel());
      },
    });
    expect(tokens.accessToken.reveal()).not.toBe("");
    expect(tokens.idToken).toBeDefined();
  });
});

describe("a login that fails", () => {
  async function started(app: Awaited<ReturnType<typeof faked>>) {
    app.protect("/orders", app.auth.guards.login());
    const first = await app.browser.get(`${app.url}/orders`, false);
    return new URL(first.headers.get("location") as string);
  }

  it("sends the browser to the login server with PKCE", async () => {
    await using app = await faked();
    const location = await started(app);
    expect(location.searchParams.get("code_challenge_method")).toBe("S256");
  });

  it("refuses a callback that no login of the browser started", async () => {
    await using app = await faked();
    const response = await fetch(`${app.url}/auth/callback?code=c&state=unknown`);
    expect(response.status).toBe(400);
  });

  it("refuses a callback that was used before", async () => {
    await using app = await faked();
    const location = await started(app);
    const before = cookies(app);
    const answer = await app.browser.get(location.href, false);
    const callback = answer.headers.get("location") as string;
    await (await app.browser.get(callback, false)).body?.cancel();
    const again = await fetch(callback, { headers: { cookie: before }, redirect: "manual" });
    expect(again.status).toBe(400);
  });

  it("refuses a login that the login server refused", async () => {
    await using app = await faked();
    const state = (await started(app)).searchParams.get("state");
    const response = await app.browser.get(
      `${app.url}/auth/callback?error=access_denied&state=${state}`,
      false,
    );
    expect(response.status).toBe(403);
  });

  it("never returns to another site", async () => {
    await using app = await faked();
    const response = await app.browser.get(
      `${app.url}/auth/login?return_to=https://evil.example.com/`,
    );
    expect(new URL(response.url).origin).toBe(app.url);
  });

  it("refuses a cookie that was changed", async () => {
    await using app = await faked();
    const cookie = await logIn(app);
    const response = await fetch(`${app.url}/orders`, {
      headers: { accept: "text/html", cookie: cookie.replaceAll(/=(.{5})/g, "=AAAAA") },
      redirect: "manual",
    });
    expect(response.status).toBe(302);
  });
});
