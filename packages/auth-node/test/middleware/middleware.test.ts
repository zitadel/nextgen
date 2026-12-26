import { ZitadelAuth } from "../../src/auth.ts";
import { ZitadelAuthError } from "../../src/failure/failure.ts";
import { fakeUser, ZitadelFakeIssuer } from "../../src/testkit/testkit.ts";

const base = "https://app.example.com/auth";

async function setup() {
  const issuer = await ZitadelFakeIssuer.create();
  const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
  const user = fakeUser({ clock: issuer.clock });
  const cookie = (await auth.sessions.save(user)).map((one) => one.split(";")[0]).join("; ");
  return { issuer, auth, cookie, routes: auth.routes() };
}

describe("ZitadelRouteHandler", () => {
  it("starts and finishes a login", async () => {
    const { routes, issuer } = await setup();
    const start = await routes(new Request(`${base}/login?returnTo=/orders`));
    const location = new URL(start.headers.get("location") as string);
    issuer.nonce = location.searchParams.get("nonce") as string;
    const cookie = start.headers.getSetCookie()[0]?.split(";")[0] as string;
    const state = location.searchParams.get("state");
    const done = await routes(
      new Request(`${base}/callback?code=c&state=${state}`, { headers: { cookie } }),
    );
    expect(done.status).toBe(302);
    expect(done.headers.get("location")).toBe("/orders");
  });

  it("logs out on POST from its own origin only", async () => {
    const { routes, cookie } = await setup();
    const post = (origin: string) =>
      routes(new Request(`${base}/logout`, { method: "POST", headers: { cookie, origin } }));
    expect((await post("https://evil.example")).status).toBe(403);
    expect((await post("https://app.example.com")).status).toBe(302);
    expect((await routes(new Request(`${base}/logout`, { headers: { cookie } }))).status).toBe(404);
  });

  it("starts a login for the named team", async () => {
    const { routes } = await setup();
    const start = await routes(new Request(`${base}/login?team=t9`));
    expect(start.headers.get("location")).toContain("urn%3Azitadel%3Aiam%3Aorg%3Aid%3At9");
  });

  it("starts a login for the named resource", async () => {
    const { routes } = await setup();
    const start = await routes(new Request(`${base}/login?resource=https%3A%2F%2Fapi.example.com`));
    const location = new URL(start.headers.get("location") as string);
    expect(location.searchParams.getAll("resource")).toEqual(["https://api.example.com"]);
  });

  it("maps a bad resource to 400", async () => {
    const { routes } = await setup();
    expect((await routes(new Request(`${base}/login?resource=nope`))).status).toBe(400);
  });

  it("maps a bad callback to 400", async () => {
    const { routes } = await setup();
    expect((await routes(new Request(`${base}/callback?state=x`))).status).toBe(400);
  });
});

describe("ZitadelSessionMiddleware", () => {
  it("runs the handler once and lets its errors through", async () => {
    const { auth, cookie } = await setup();
    const next = vi.fn(async () => Promise.reject(new ZitadelAuthError("renewal_refused", {})));
    const request = new Request("https://app.example.com/", { headers: { cookie } });
    await expect(auth.middleware().handle(request, next)).rejects.toMatchObject({
      code: "renewal_refused",
    });
    expect(next).toHaveBeenCalledOnce();
  });

  it("hands the session to the handler", async () => {
    const { auth, cookie } = await setup();
    const request = new Request("https://app.example.com/", { headers: { cookie } });
    const response = await auth
      .middleware()
      .handle(request, async (_request, { session }) => new Response(session?.userId));
    expect(await response.text()).toBe("user-1");
  });

  it("answers a refused login with 403", async () => {
    const { routes } = await setup();
    const start = await routes(new Request(`${base}/login`));
    const cookie = start.headers.getSetCookie()[0]?.split(";")[0] as string;
    const state = new URL(start.headers.get("location") as string).searchParams.get("state");
    const refused = await routes(
      new Request(`${base}/callback?error=access_denied&state=${state}`, { headers: { cookie } }),
    );
    expect(refused.status).toBe(403);
  });
});
