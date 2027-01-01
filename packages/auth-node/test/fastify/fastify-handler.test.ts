import { request as send } from "node:http";

import Fastify, { type FastifyInstance } from "fastify";

import { ZitadelAuth } from "../../src/auth.ts";
import type { ZitadelGuard } from "../../src/guard/guard.ts";
import { ZitadelAllGuards } from "../../src/guard/guards.ts";
import { ZitadelAuthError } from "../../src/failure/failure.ts";
import { ZitadelRole, ZitadelResourceUrl } from "../../src/identifier/identifier.ts";
import { fastifyContext, toFastifyHook } from "../../src/fastify/fastify-handler.ts";
import { fakeUser, ZitadelFakeUser } from "../../src/testkit/fakes.ts";
import { ZitadelFakeIssuer } from "../../src/testkit/issuer.ts";

async function setup() {
  const issuer = await ZitadelFakeIssuer.create();
  const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
  const api = auth.resource(ZitadelResourceUrl.from("https://orders.example.com"), {
    audiences: [issuer.clientId as never],
  });
  const admin = ZitadelRole.from("admin");
  const token = (user: ZitadelFakeUser) => issuer.token(user, { audience: issuer.clientId });
  return { issuer, auth, api, admin, token };
}

async function start(build: (app: FastifyInstance) => void) {
  const app = Fastify();
  build(app);
  const url = await app.listen({ port: 0, host: "127.0.0.1" });
  return { url, [Symbol.dispose]: () => void app.close() };
}

describe("toFastifyHook", () => {
  it("answers a call without a token with 401 and a bearer challenge, and skips the route", async () => {
    const { api, admin, auth } = await setup();
    let ran = false;
    using server = await start((app) => {
      app.get(
        "/orders",
        { preHandler: toFastifyHook(new ZitadelAllGuards(api.guard(), auth.guards.role(admin))) },
        async () => {
          ran = true;
          return "ran";
        },
      );
    });
    const response = await fetch(`${server.url}/orders`);
    expect(response.status).toBe(401);
    expect(response.headers.get("www-authenticate")).toContain("Bearer");
    expect(ran).toBe(false);
  });

  it("answers a token without the role with 403", async () => {
    const { api, admin, auth, token } = await setup();
    using server = await start((app) => {
      app.get(
        "/orders",
        { preHandler: toFastifyHook(new ZitadelAllGuards(api.guard(), auth.guards.role(admin))) },
        async () => "ran",
      );
    });
    const bearer = await token(ZitadelFakeUser.named("user-1"));
    const response = await fetch(`${server.url}/orders`, {
      headers: { authorization: `Bearer ${bearer}` },
    });
    expect(response.status).toBe(403);
  });

  it("gives the handler the caller of a token with the role", async () => {
    const { api, admin, auth, token } = await setup();
    using server = await start((app) => {
      app.get(
        "/orders",
        { preHandler: toFastifyHook(new ZitadelAllGuards(api.guard(), auth.guards.role(admin))) },
        async (request) => fastifyContext(request)?.principal?.id,
      );
    });
    const bearer = await token(ZitadelFakeUser.named("user-1").withRole(admin));
    const response = await fetch(`${server.url}/orders`, {
      headers: { authorization: `Bearer ${bearer}` },
    });
    expect(response.status).toBe(200);
    await expect(response.text()).resolves.toBe("user-1");
  });

  it("sends a guest to the login with a redirect", async () => {
    const { auth } = await setup();
    using server = await start((app) => {
      app.get("/me", { preHandler: toFastifyHook(auth.guards.login()) }, async () => "ran");
    });
    const response = await fetch(`${server.url}/me`, { redirect: "manual" });
    expect(response.status).toBe(302);
    expect(response.headers.get("location")).toBeTruthy();
  });

  it("gives the session of a cookie to the handler", async () => {
    const { auth, issuer } = await setup();
    using server = await start((app) => {
      app.get("/me", { preHandler: toFastifyHook(auth.guards.login()) }, async (request) => {
        return fastifyContext(request)?.session?.userId;
      });
    });
    const cookie = (await auth.sessions.save(fakeUser({ clock: issuer.clock })))
      .map((one) => one.split(";")[0])
      .join("; ");
    const response = await fetch(`${server.url}/me`, { headers: { cookie } });
    await expect(response.text()).resolves.toBe("user-1");
  });

  it("gives the handler no session to a guest of the session middleware", async () => {
    const { auth } = await setup();
    using server = await start((app) => {
      app.get("/guest", { preHandler: toFastifyHook(auth.middleware()) }, async (request) => {
        return fastifyContext(request)?.session?.userId ?? "nobody";
      });
    });
    const response = await fetch(`${server.url}/guest`);
    await expect(response.text()).resolves.toBe("nobody");
  });

  it("sends the headers of a proceed step to the client", async () => {
    const guard: ZitadelGuard = {
      decide: async () => ({ kind: "proceed", headers: new Headers({ "dpop-nonce": "n-1" }) }),
    };
    using server = await start((app) => {
      app.get("/checked", { preHandler: toFastifyHook(guard) }, async () => "ran");
    });
    const response = await fetch(`${server.url}/checked`);
    expect(response.headers.get("dpop-nonce")).toBe("n-1");
  });

  it("answers 400 for a host with a path, and does not run the route", async () => {
    const { auth } = await setup();
    using server = await start((app) => {
      app.get("/me", { preHandler: toFastifyHook(auth.guards.login()) }, async () => "ran");
    });
    const port = Number(new URL(server.url).port);
    const status = await new Promise((resolve) => {
      send(
        { port, host: "127.0.0.1", path: "/me", headers: { host: "api.example.com/other?" } },
        (response) => {
          response.resume();
          resolve(response.statusCode);
        },
      ).end();
    });
    expect(status).toBe(400);
  });

  it("does not send the reason of a guard that fails", async () => {
    const broken: ZitadelGuard = { decide: async () => Promise.reject(new Error("secret")) };
    using server = await start((app) => {
      app.get("/broken", { preHandler: toFastifyHook(broken) }, async () => "ran");
    });
    const response = await fetch(`${server.url}/broken`);
    expect(response.status).toBe(500);
    await expect(response.text()).resolves.not.toContain("secret");
  });

  it("refuses at setup a guard that reads the body, which a preHandler cannot give", () => {
    const reads: ZitadelGuard = {
      bodyLimit: 1024,
      decide: async () => ({ kind: "proceed" }),
    };
    expect(() => toFastifyHook(reads)).toThrow(ZitadelAuthError);
  });
});
