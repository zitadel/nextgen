import { serve as serveHono } from "@hono/node-server";
import { H3, serve as serveH3 } from "h3";
import { Hono } from "hono";
import type { AddressInfo } from "node:net";

import { ZitadelAuth } from "../src/auth.ts";
import { wrap, type ZitadelGuard } from "../src/guard/guard.ts";
import { ZitadelResourceUrl } from "../src/identifier/identifier.ts";
import { ZitadelFakeIssuer } from "../src/node/fake-issuer.ts";
import { application, Browser, cookies } from "./fixture.ts";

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

type Handler = (request: Request) => Promise<Response>;

// The routes of one application, the same for each framework.
function routes(auth: ZitadelAuth, clientId: string): Record<string, Handler> {
  const api = auth.resource(ZitadelResourceUrl.from("https://orders.example.com"), {
    audiences: [clientId as never],
  });
  const reads: ZitadelGuard = {
    async decide(request) {
      await request.clone().text();
      return { kind: "proceed" };
    },
  };
  const echo = async (request: Request) => new Response(await request.text());
  return {
    "/me": wrap(
      auth.guards.login(),
      async (_request, { session }) => new Response(session?.userId),
    ),
    "/guest": (request) =>
      auth
        .middleware()
        .handle(
          request,
          async (_request, { session }) => new Response(session?.userId ?? "nobody"),
        ),
    "/api": wrap(api.guard(), echo),
    "/signed": wrap(reads, echo),
  };
}

type Start = (
  app: () => { auth: Handler; paths: Record<string, Handler> },
) => Promise<{ port: number; close(): unknown }>;

const h3: Start = async (app) => {
  const router = new H3();
  router.all("/auth/**", (event) => app().auth(event.req));
  for (const path of ["/me", "/guest", "/api", "/signed"]) {
    router.all(path, (event) => (app().paths[path] as Handler)(event.req));
  }
  const server = serveH3(router, { port: 0, hostname: "127.0.0.1", silent: true });
  await server.ready();
  return { port: Number(new URL(server.url as string).port), close: () => server.close(true) };
};

const hono: Start = async (app) => {
  const router = new Hono();
  router.all("/auth/*", (context) => app().auth(context.req.raw));
  for (const path of ["/me", "/guest", "/api", "/signed"]) {
    router.all(path, (context) => (app().paths[path] as Handler)(context.req.raw));
  }
  return new Promise((resolve) => {
    const server = serveHono(
      { fetch: router.fetch, port: 0, hostname: "127.0.0.1" },
      (address: AddressInfo) => resolve({ port: address.port, close: () => server.close() }),
    );
  });
};

describe.each([
  ["H3", h3],
  ["Hono", hono],
])("an application with %s", (_name, start) => {
  async function open() {
    const issuer = await ZitadelFakeIssuer.listen();
    let made: ReturnType<Parameters<Start>[0]> | undefined;
    const server = await start(() => made as NonNullable<typeof made>);
    const url = `http://127.0.0.1:${server.port}`;
    const auth = new ZitadelAuth(
      { ...issuer.config(), redirectUrl: `${url}/auth/callback` },
      { clock: issuer.clock },
    );
    made = { auth: auth.routes(), paths: routes(auth, issuer.clientId) };
    const browser = new Browser();
    return {
      issuer,
      url,
      browser,
      async [Symbol.asyncDispose]() {
        server.close();
        await issuer[Symbol.asyncDispose]();
      },
    };
  }

  it("logs in, gives the session and logs out", async () => {
    await using app = await open();
    await expect((await app.browser.get(`${app.url}/guest`)).text()).resolves.toBe("nobody");
    await expect((await app.browser.get(`${app.url}/me`)).text()).resolves.toBe("user-1");
    await expect((await app.browser.get(`${app.url}/guest`)).text()).resolves.toBe("user-1");
    const out = await app.browser.get(`${app.url}/auth/logout`, false, { method: "POST" });
    expect(out.status).toBe(303);
    expect(cookies(app as never)).not.toContain("session");
  });

  it("guards an API and leaves the body to the handler", async () => {
    await using app = await open();
    const post = (path: string, authorization?: string) =>
      fetch(`${app.url}${path}`, {
        method: "POST",
        body: "hello",
        ...(authorization && { headers: { authorization } }),
      });
    expect((await post("/api")).status).toBe(401);
    const token = await app.issuer.token();
    await expect((await post("/api", `Bearer ${token}`)).text()).resolves.toBe("hello");
    await expect((await post("/signed")).text()).resolves.toBe("hello");
  });
});
