import { ZitadelResourceUrl, ZitadelScope, ZitadelRole } from "../src/identifier/identifier.ts";
import type { ZitadelProtectedResourceOptions } from "../src/resource/resource.ts";
import { ZitadelRemoteVerifier } from "../src/resource/verifier.ts";
import { api, type App, application } from "./fixture.ts";

async function call(
  app: App,
  options: ZitadelProtectedResourceOptions,
  token: string | undefined,
): Promise<number> {
  const path = `/api/${crypto.randomUUID()}`;
  app.protect(path, app.auth.resource(ZitadelResourceUrl.from(api), options).guard());
  const headers = token === undefined ? undefined : { authorization: `Bearer ${token}` };
  const response = await fetch(`${app.url}${path}`, { ...(headers && { headers }) });
  await response.body?.cancel();
  return response.status;
}

describe("an API", () => {
  it("accepts the token of the login and refuses others", async () => {
    await using app = await application("zitadel");
    app.protect("/orders", app.auth.guards.login());
    const login = await app.browser.get(`${app.url}/orders`);
    const token = login.headers.get("x-token") as string;
    await login.body?.cancel();
    await expect(call(app, {}, token)).resolves.toBe(200);
    // The mock answers introspection without the claims of the login, so its
    // user counts as a service there.
    const introspection = {
      verifier: new ZitadelRemoteVerifier(app.auth.tokenClient),
      callers: ["service"] as const,
    };
    await expect(call(app, introspection, token)).resolves.toBe(200);
    await expect(call(app, { roles: [ZitadelRole.from("admin")] }, token)).resolves.toBe(200);
    await expect(call(app, { roles: [ZitadelRole.from("owner")] }, token)).resolves.toBe(403);
    await expect(call(app, {}, `${token}x`)).resolves.toBe(401);
    await expect(call(app, {}, undefined)).resolves.toBe(401);
  });
});

describe("an API and its callers", () => {
  const bearer = async (app: App) => {
    const source = app.auth.tokens.service({ resource: ZitadelResourceUrl.from(api) });
    return (await source.token()).reveal();
  };

  it("refuses a service where only users may call", async () => {
    await using app = await application("zitadel");
    app.protect("/orders", app.auth.guards.login());
    const login = await app.browser.get(`${app.url}/orders`);
    const token = login.headers.get("x-token") as string;
    await login.body?.cancel();
    const introspection = {
      verifier: new ZitadelRemoteVerifier(app.auth.tokenClient),
      callers: ["user"] as const,
    };
    await expect(call(app, introspection, token)).resolves.toBe(403);
  });

  it("names the scope that is missing", async () => {
    await using app = await application("zitadel");
    const resource = app.auth.resource(ZitadelResourceUrl.from(api), {
      callers: ["user", "service"],
      scopes: [ZitadelScope.from("orders:write")],
    });
    app.protect("/api", resource.guard());
    const response = await fetch(`${app.url}/api`, {
      headers: { authorization: `Bearer ${await bearer(app)}` },
    });
    expect(response.status).toBe(403);
    expect(response.headers.get("www-authenticate")).toContain('scope="orders:write"');
  });

  it("starts no login at an API guard", async () => {
    await using app = await application("zitadel");
    app.protect("/api", app.auth.resource(ZitadelResourceUrl.from(api)).guard());
    const response = await app.browser.get(`${app.url}/api`, false);
    expect(response.headers.get("location")).toBeNull();
    expect(response.status).toBe(401);
  });
});
