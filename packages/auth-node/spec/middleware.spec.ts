import { application } from "./fixture.ts";

describe("the middleware", () => {
  it("gives the session to the application", async () => {
    await using app = await application("zitadel");
    app.protect("/orders", app.auth.guards.login());
    await (await app.browser.get(`${app.url}/orders`)).body?.cancel();
    const cookie = [...app.browser.cookies].map((pair) => pair.join("=")).join("; ");
    const request = new Request(`${app.url}/page`, { headers: { cookie } });
    const response = await app.auth
      .middleware()
      .handle(request, async (_request, { session }) => new Response(session?.userId ?? "nobody"));
    await expect(response.text()).resolves.toBe("ada");
  });
});

describe("a request without a session", () => {
  it("reaches the handler as a guest", async () => {
    await using app = await application("zitadel");
    const response = await app.auth
      .middleware()
      .handle(
        new Request(`${app.url}/page`),
        async (_request, { session }) => new Response(session?.userId ?? "nobody"),
      );
    await expect(response.text()).resolves.toBe("nobody");
  });
});
