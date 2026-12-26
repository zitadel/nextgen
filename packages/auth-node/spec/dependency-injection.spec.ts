import { ZitadelAuthError } from "../src/failure/failure.ts";
import { ZitadelMemoryCache } from "../src/port/port.ts";
import { application, cookies } from "./fixture.ts";

describe("own parts", () => {
  it("uses the cache and the login hook of the application", async () => {
    const seen: string[] = [];
    const cache = new ZitadelMemoryCache();
    const put = cache.put.bind(cache);
    cache.put = (key, value, life) => {
      seen.push("cache");
      return put(key, value, life);
    };
    await using app = await application("zitadel", {
      cache,
      loginHooks: [
        {
          afterLogin: async (session) => {
            seen.push(session.userId);
            return session;
          },
        },
      ],
    });
    app.protect("/orders", app.auth.guards.login());
    await (await app.browser.get(`${app.url}/orders`)).body?.cancel();
    expect(seen).toContain("ada");
    expect(seen).toContain("cache");
  });
});

describe("own parts that fail", () => {
  it("ends a login that the hook refuses", async () => {
    await using app = await application("zitadel", {
      loginHooks: [
        {
          afterLogin: async () => {
            throw new ZitadelAuthError("login_refused", {});
          },
        },
      ],
    });
    app.protect("/orders", app.auth.guards.login());
    const response = await app.browser.get(`${app.url}/orders`);
    expect(response.status).toBe(403);
    expect(cookies(app)).not.toContain("zitadel_session=");
  });
});
