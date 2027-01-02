import { createServer, request as send } from "node:http";
import type { AddressInfo } from "node:net";

import { createMcpHandler, McpServer } from "@modelcontextprotocol/server";
import Fastify, { type FastifyInstance } from "fastify";

import { ZitadelAuth } from "../../src/auth.ts";
import type { ZitadelGuard } from "../../src/guard/guard.ts";
import { ZitadelAllGuards } from "../../src/guard/guards.ts";
import { ZitadelAuthError } from "../../src/failure/failure.ts";
import { ZitadelRole, ZitadelResourceUrl } from "../../src/identifier/identifier.ts";
import {
  fastifyContext,
  toFastifyHook,
  toFastifyRoutes,
} from "../../src/fastify/fastify-handler.ts";
import { ZitadelMcpEndpoint, caller } from "../../src/policy/index.ts";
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
        { onRequest: toFastifyHook(new ZitadelAllGuards(api.guard(), auth.guards.role(admin))) },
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
        { onRequest: toFastifyHook(new ZitadelAllGuards(api.guard(), auth.guards.role(admin))) },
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
        { onRequest: toFastifyHook(new ZitadelAllGuards(api.guard(), auth.guards.role(admin))) },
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
      app.get("/me", { onRequest: toFastifyHook(auth.guards.login()) }, async () => "ran");
    });
    const response = await fetch(`${server.url}/me`, {
      redirect: "manual",
      headers: { accept: "text/html" },
    });
    expect(response.status).toBe(302);
    expect(response.headers.get("location")).toBeTruthy();
  });

  it("gives the session of a cookie to the handler", async () => {
    const { auth, issuer } = await setup();
    using server = await start((app) => {
      app.get("/me", { onRequest: toFastifyHook(auth.guards.login()) }, async (request) => {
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
      app.get("/guest", { onRequest: toFastifyHook(auth.middleware()) }, async (request) => {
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
      app.get("/checked", { onRequest: toFastifyHook(guard) }, async () => "ran");
    });
    const response = await fetch(`${server.url}/checked`);
    expect(response.headers.get("dpop-nonce")).toBe("n-1");
  });

  it("answers 400 for a host with a path, and does not run the route", async () => {
    const { auth } = await setup();
    using server = await start((app) => {
      app.get("/me", { onRequest: toFastifyHook(auth.guards.login()) }, async () => "ran");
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
      app.get("/broken", { onRequest: toFastifyHook(broken) }, async () => "ran");
    });
    const response = await fetch(`${server.url}/broken`);
    expect(response.status).toBe(500);
    await expect(response.text()).resolves.not.toContain("secret");
  });

  it("refuses at setup a guard that declares the body it reads", () => {
    const reads: ZitadelGuard = {
      bodyLimit: 1024,
      decide: async () => ({ kind: "proceed" }),
    };
    expect(() => toFastifyHook(reads)).toThrow(ZitadelAuthError);
  });

  it("refuses an anonymous invalid body with 401, before the schema of the route runs", async () => {
    const { api } = await setup();
    using server = await start((app) => {
      app.post(
        "/orders",
        {
          onRequest: toFastifyHook(api.guard()),
          schema: {
            body: {
              type: "object",
              required: ["item"],
              properties: { item: { type: "string" } },
            },
          },
        },
        async () => "ran",
      );
    });
    const response = await fetch(`${server.url}/orders`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: "{}",
    });
    expect(response.status).toBe(401);
    await expect(response.text()).resolves.not.toMatch(/item|required|schema/);
  });

  it("answers 500 and does not run the route for a guard that reads the body", async () => {
    let ran = false;
    const reads: ZitadelGuard = {
      decide: async (request) => {
        await request.text();
        return { kind: "proceed" };
      },
    };
    using server = await start((app) => {
      app.post("/signed", { onRequest: toFastifyHook(reads) }, async () => {
        ran = true;
        return "ran";
      });
    });
    const response = await fetch(`${server.url}/signed`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: '{"amount":1}',
    });
    expect(response.status).toBe(500);
    expect(ran).toBe(false);
  });
});

describe("toFastifyRoutes", () => {
  const echo = async (request: Request) =>
    new Response(
      encodeURIComponent(
        `${request.method} ${new URL(request.url).pathname} ${await request.text()}`,
      ),
    );

  it("gives a form post to the handler as it was sent", async () => {
    using server = await start((app) => {
      app.register(toFastifyRoutes(echo, ["/auth/*"]));
    });
    const response = await fetch(`${server.url}/auth/logout`, {
      method: "POST",
      headers: { "content-type": "application/x-www-form-urlencoded" },
      body: "id_token_hint=a&state=b",
    });
    expect(response.status).toBe(200);
    await expect(response.text()).resolves.toBe(
      encodeURIComponent("POST /auth/logout id_token_hint=a&state=b"),
    );
  });

  it("gives a JSON body to the handler as the exact bytes that were sent", async () => {
    using server = await start((app) => {
      app.register(toFastifyRoutes(echo, ["/mcp"]));
    });
    const sent = '{ "jsonrpc" : "2.0" , "id": 1 }';
    const response = await fetch(`${server.url}/mcp`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: sent,
    });
    await expect(response.text()).resolves.toBe(encodeURIComponent(`POST /mcp ${sent}`));
  });

  it("gives every method to the handler, and keeps the parser of another route", async () => {
    using server = await start((app) => {
      app.register(toFastifyRoutes(echo, ["/mcp"]));
      app.post("/json", async (request) => ({
        parsed: (request.body as { a?: number }).a === 1,
      }));
    });
    const methods = await Promise.all(
      ["GET", "POST", "DELETE"].map((method) => fetch(`${server.url}/mcp`, { method })),
    );
    expect(methods.map((response) => response.status)).toEqual([200, 200, 200]);
    const json = await fetch(`${server.url}/json`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: '{"a":1}',
    });
    await expect(json.json()).resolves.toEqual({ parsed: true });
  });

  it("streams a response, so the client reads a chunk before the handler finishes", async () => {
    let release!: () => void;
    const released = new Promise<void>((resolve) => {
      release = resolve;
    });
    const events = async () =>
      new Response(
        new ReadableStream({
          async start(controller) {
            const encoder = new TextEncoder();
            controller.enqueue(encoder.encode("first "));
            await released;
            controller.enqueue(encoder.encode("second"));
            controller.close();
          },
        }),
        { headers: { "content-type": "text/event-stream" } },
      );
    using server = await start((app) => {
      app.register(toFastifyRoutes(events, ["/events"]));
    });
    const response = await fetch(`${server.url}/events`);
    const reader = response.body!.getReader();
    const decoder = new TextDecoder();
    const first = await reader.read();
    expect(decoder.decode(first.value)).toBe("first ");
    release();
    let rest = "";
    for (let chunk = await reader.read(); !chunk.done; chunk = await reader.read()) {
      rest += decoder.decode(chunk.value);
    }
    expect(rest).toBe("second");
    expect(response.headers.get("content-type")).toBe("text/event-stream");
  });

  it("answers 400 for a target in absolute form, and does not run the handler", async () => {
    let ran = false;
    using server = await start((app) => {
      app.register(
        toFastifyRoutes(async () => {
          ran = true;
          return new Response("ran");
        }, ["/mcp"]),
      );
    });
    const port = Number(new URL(server.url).port);
    const status = await new Promise((resolve) => {
      send(
        {
          port,
          host: "127.0.0.1",
          path: `http://127.0.0.1:${port}/mcp?x=1`,
          headers: { host: `127.0.0.1:${port}` },
        },
        (response) => {
          response.resume();
          resolve(response.statusCode);
        },
      ).end();
    });
    expect(status).toBe(400);
    expect(ran).toBe(false);
  });

  it("serves the MCP endpoint of a token, refuses a guest, and answers its metadata", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
    const port = await new Promise<number>((resolve) => {
      const probe = createServer().listen(0, "127.0.0.1", () => {
        const { port: open } = probe.address() as AddressInfo;
        probe.close(() => resolve(open));
      });
    });
    const resourceUrl = `http://localhost:${port}/mcp`;
    const endpoint = new ZitadelMcpEndpoint(
      auth,
      createMcpHandler(() => {
        const server = new McpServer({ name: "todos", version: "1" });
        server.registerTool("whoami", { description: "Says who you are." }, (ctx) => ({
          content: [{ type: "text", text: caller(ctx)?.id ?? "" }],
        }));
        return server;
      }),
      { resourceUrl: ZitadelResourceUrl.from(resourceUrl) },
    );
    const app = Fastify();
    await app.register(
      toFastifyRoutes(endpoint.fetch, ["/mcp", "/.well-known/oauth-protected-resource/mcp"]),
    );
    await app.listen({ port, host: "127.0.0.1" });
    try {
      const headers = {
        "content-type": "application/json",
        accept: "application/json, text/event-stream",
      };
      const call = JSON.stringify({
        jsonrpc: "2.0",
        id: 1,
        method: "tools/call",
        params: { name: "whoami", arguments: {} },
      });
      const guest = await fetch(resourceUrl, { method: "POST", headers, body: call });
      expect(guest.status).toBe(401);
      expect(guest.headers.get("www-authenticate")).toContain("Bearer");
      const bearer = await issuer.token(ZitadelFakeUser.named("user-1"), { audience: resourceUrl });
      const listed = await fetch(resourceUrl, {
        method: "POST",
        headers: { ...headers, authorization: `Bearer ${bearer}` },
        body: JSON.stringify({ jsonrpc: "2.0", id: 2, method: "tools/list" }),
      });
      expect(listed.status).toBe(200);
      await expect(listed.text()).resolves.toContain("whoami");
      const metadata = await fetch(
        `http://localhost:${port}/.well-known/oauth-protected-resource/mcp`,
      );
      expect(metadata.status).toBe(200);
      await expect(metadata.json()).resolves.toHaveProperty("resource", resourceUrl);
    } finally {
      await app.close();
    }
  });
});
