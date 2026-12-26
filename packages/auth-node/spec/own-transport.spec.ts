import { application, server } from "./fixture.ts";

describe("own transport", () => {
  it("carries every call to the server", async () => {
    const calls: string[] = [];
    await using app = await application("zitadel", {
      fetch: (input, init) => {
        const request = new Request(input, init);
        calls.push(request.url);
        return fetch(request);
      },
    });
    app.protect("/orders", app.auth.guards.login());
    await (await app.browser.get(`${app.url}/orders`)).body?.cancel();
    expect(calls).toContain(`${server}/zitadel/token`);
  });
});
