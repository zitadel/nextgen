import { createServer, request as send } from "node:http";
import type { AddressInfo } from "node:net";

import express from "express";

import { ZitadelAuth } from "../../src/auth.ts";
import { ZitadelV4Dialect } from "../../src/dialect/dialect.ts";
import type { ZitadelGuard } from "../../src/guard/guard.ts";
import { ZitadelSecret } from "../../src/credential/credential.ts";
import { ZitadelAllGuards } from "../../src/guard/guards.ts";
import { ZitadelResourceUrl } from "../../src/identifier/identifier.ts";
import {
  nodeClientAddress,
  nodeContext,
  toNodeHandler,
  toNodeMiddleware,
} from "../../src/node/node-handler.ts";
import { fakeUser } from "../../src/testkit/fakes.ts";
import { ZitadelFakeIssuer } from "../../src/testkit/issuer.ts";

async function serve(handler: (request: Request) => Promise<Response>) {
  const server = createServer(toNodeHandler(handler)).listen(0, "127.0.0.1");
  await new Promise((resolve) => server.once("listening", resolve));
  const url = `http://127.0.0.1:${(server.address() as AddressInfo).port}/a?b=1`;
  return { url, close: () => server.close() };
}

describe("toNodeHandler", () => {
  it.each([
    ["127.0.0.1", "127.0.0.1"],
    ["::", "127.0.0.1"],
  ])("tells the hosted proxy the peer of a listener on %s", async (listen, peer) => {
    const server = createServer(
      toNodeHandler(async (request) => {
        const noted = (request as Request & { [key: symbol]: unknown })[
          Symbol.for("zitadel.auth.peer")
        ];
        return new Response(String(noted));
      }),
    ).listen(0, listen);
    await new Promise((resolve) => server.once("listening", resolve));
    const { port } = server.address() as AddressInfo;
    const response = await fetch(`http://127.0.0.1:${port}/`);
    await expect(response.text()).resolves.toBe(peer);
    server.close();
  });

  it.each(["api.example.com/other?", "api.example.com#", "user@api.example.com"])(
    "refuses the host %s",
    async (host) => {
      const server = createServer(toNodeHandler(async () => new Response("ran"))).listen(
        0,
        "127.0.0.1",
      );
      await new Promise((resolve) => server.once("listening", resolve));
      const { port } = server.address() as AddressInfo;
      const status = await new Promise((resolve) => {
        send({ port, host: "127.0.0.1", path: "/orders", headers: { host } }, (response) => {
          response.resume();
          resolve(response.statusCode);
        }).end();
      });
      expect(status).toBe(400);
      server.close();
    },
  );

  it("passes the request and writes the response with all cookies", async () => {
    const app = await serve(async (request) => {
      const headers = new Headers({ "x-address": nodeClientAddress(request) ?? "" });
      headers.append("set-cookie", "a=1");
      headers.append("set-cookie", "b=2");
      const url = new URL(request.url);
      return new Response(`${url.pathname}${url.search} ${await request.text()}`, {
        status: 201,
        headers,
      });
    });
    const response = await fetch(app.url, { method: "POST", body: "hello" });
    expect(response.status).toBe(201);
    await expect(response.text()).resolves.toBe("/a?b=1 hello");
    expect(response.headers.getSetCookie()).toEqual(["a=1", "b=2"]);
    expect(response.headers.get("x-address")).toBe("127.0.0.1");
    app.close();
  });

  it("keeps a double slash in the path and cancels the body of a client that left", async () => {
    let cancelled = false;
    let path = "";
    const app = await serve(async (request) => {
      path = new URL(request.url).pathname;
      const body = new ReadableStream({
        start: (controller) => controller.enqueue(new Uint8Array([1])),
        cancel: () => {
          cancelled = true;
        },
      });
      return new Response(body);
    });
    const aborted = new AbortController();
    const response = await fetch(`${new URL(app.url).origin}//evil.example/x`, {
      signal: aborted.signal,
    });
    await response.body?.getReader().read();
    aborted.abort();
    await vi.waitFor(() => expect(cancelled).toBe(true));
    expect(path).toBe("//evil.example/x");
    app.close();
  });

  it("answers 400 for a target in absolute form, and does not run the handler", async () => {
    let ran = false;
    const app = await serve(async () => {
      ran = true;
      return new Response("ran");
    });
    const port = Number(new URL(app.url).port);
    const status = await new Promise((resolve) => {
      send(
        {
          port,
          host: "127.0.0.1",
          path: `http://127.0.0.1:${port}/a?b=1`,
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
    app.close();
  });

  it("answers 500 without the reason when the handler fails", async () => {
    const app = await serve(async () => Promise.reject(new Error("secret")));
    const response = await fetch(app.url);
    expect(response.status).toBe(500);
    await expect(response.text()).resolves.toBe("");
    app.close();
  });
});

// Express 5 has no types of its own, and its API is the same here.
const express5 = (await import("express-5" as string)) as { readonly default: typeof express };

describe.each([
  ["Express 4", express],
  ["Express 5", express5.default],
])("toNodeMiddleware on %s", (_name, framework) => {
  async function start() {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), {
      fetch: issuer.fetch,
      clock: issuer.clock,
      dialect: new ZitadelV4Dialect(),
    });
    const app = framework();
    app.use("/auth", toNodeHandler(auth.routes()));
    app.get("/me", toNodeMiddleware(auth.guards.login()), (req, res) => {
      res.send(nodeContext(req)?.session?.userId);
    });
    app.get(
      "/both",
      toNodeMiddleware(auth.middleware()),
      toNodeMiddleware(auth.guards.login()),
      (req, res) => {
        res.send(nodeContext(req)?.principal?.id);
      },
    );
    app.get("/guest", toNodeMiddleware(auth.middleware()), (req, res) => {
      res.send(nodeContext(req)?.session?.userId ?? "nobody");
    });
    const api = auth.resource(ZitadelResourceUrl.from("https://orders.example.com"), {
      audiences: [issuer.clientId as never],
    });
    app.post("/api", toNodeMiddleware(api.guard()), framework.json(), (req, res) => {
      res.json({ user: nodeContext(req)?.principal?.id, body: req.body });
    });
    app.get(
      "/chain",
      toNodeMiddleware(api.guard()),
      toNodeMiddleware(auth.guards.login()),
      (_req, res) => {
        res.send("ran");
      },
    );
    app.get(
      "/kept",
      toNodeMiddleware(api.guard()),
      toNodeMiddleware(auth.middleware()),
      (req, res) => {
        res.send(nodeContext(req)?.principal?.id);
      },
    );
    const reads: ZitadelGuard = {
      async decide(request) {
        await request.clone().text();
        return { kind: "proceed" };
      },
    };
    app.post("/signed", toNodeMiddleware(reads), (req, res) => {
      res.send(String(req.body));
    });
    app.post("/parsed", framework.text(), toNodeMiddleware(reads), (req, res) => {
      res.send(req.body);
    });
    app.post("/json-first", framework.json(), toNodeMiddleware(reads), (_req, res) => {
      res.send("ran");
    });
    app.get(
      "/broken",
      toNodeMiddleware({ decide: async () => Promise.reject(new Error("secret")) }),
    );
    app.use(((error, _req, res, _next) => {
      res.status(500).send(`caught ${(error as Error).message}`);
    }) as express.ErrorRequestHandler);
    const server = app.listen(0, "127.0.0.1");
    await new Promise((resolve) => server.once("listening", resolve));
    const origin = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
    const get = (path: string, cookie = "", init: RequestInit = {}) =>
      fetch(`${origin}${path}`, {
        redirect: "manual",
        ...init,
        headers: { accept: "text/html", cookie, ...(init.headers as Record<string, string>) },
      });
    const cookie = async () =>
      (await auth.sessions.save(fakeUser({ clock: issuer.clock })))
        .map((one) => one.split(";")[0])
        .join("; ");
    return { issuer, auth, get, cookie, [Symbol.dispose]: () => void server.close() };
  }

  it("logs in through the mounted routes and passes the login guard", async () => {
    using app = await start();
    const guest = await app.get("/me");
    expect(guest.status).toBe(302);
    const begin = await app.get("/auth/login?return_to=/me");
    const location = new URL(begin.headers.get("location") as string);
    app.issuer.nonce = location.searchParams.get("nonce") as string;
    const attempt = begin.headers.getSetCookie()[0]?.split(";")[0] as string;
    const done = await app.get(
      `/auth/callback?code=c&state=${location.searchParams.get("state")}`,
      attempt,
    );
    expect(done.headers.get("location")).toBe("/me");
    const session = done.headers
      .getSetCookie()
      .map((one) => one.split(";")[0] as string)
      .filter((one) => !one.endsWith("="))
      .join("; ");
    await expect((await app.get("/me", session)).text()).resolves.toBe("user-1");
  });

  it("does not take the caller of another instance", async () => {
    using app = await start();
    const secrets = [ZitadelSecret.from("another-secret-".repeat(3))];
    const other = new ZitadelAuth(app.issuer.config({ secrets }), {
      fetch: app.issuer.fetch,
      clock: app.issuer.clock,
    });
    const login = app.auth.guards.login();
    const server = framework();
    for (const [path, guard] of [
      ["/one", login],
      ["/all", new ZitadelAllGuards(login, login)],
    ] as const) {
      server.get(
        path,
        toNodeMiddleware(guard),
        toNodeMiddleware(other.middleware()),
        (req, res) => {
          res.send(`${nodeContext(req)?.principal?.id},${nodeContext(req)?.session?.userId}`);
        },
      );
    }
    const listening = server.listen(0, "127.0.0.1");
    await new Promise((resolve) => listening.once("listening", resolve));
    const origin = `http://127.0.0.1:${(listening.address() as AddressInfo).port}`;
    const headers = { cookie: await app.cookie() };
    for (const path of ["/one", "/all"]) {
      const response = await fetch(`${origin}${path}`, { headers });
      await expect(response.text()).resolves.toBe("undefined,undefined");
    }
    listening.close();
  });

  it("logs out on POST", async () => {
    using app = await start();
    const out = await app.get("/auth/logout", await app.cookie(), { method: "POST" });
    expect(out.status).toBe(303);
    expect(out.headers.getSetCookie().length).toBeGreaterThan(0);
  });

  it("gives the session to the handler, also behind two steps", async () => {
    using app = await start();
    const cookie = await app.cookie();
    await expect((await app.get("/guest")).text()).resolves.toBe("nobody");
    const answer = await app.get("/both", cookie);
    await expect(answer.text()).resolves.toBe("user-1");
    const set = answer.headers.getSetCookie();
    expect(new Set(set).size).toBe(set.length);
  });

  it("guards an API and leaves the body to the parser", async () => {
    using app = await start();
    const post = (authorization?: string) =>
      app.get("/api", "", {
        method: "POST",
        body: '{"a":1}',
        headers: { "content-type": "application/json", ...(authorization && { authorization }) },
      });
    const refused = await post();
    expect(refused.status).toBe(401);
    expect(refused.headers.get("www-authenticate")).toContain("Bearer");
    const answer = await post(`Bearer ${await app.issuer.token()}`);
    await expect(answer.json()).resolves.toEqual({ user: "user-1", body: { a: 1 } });
  });

  it.each(["/signed", "/parsed"])(
    "keeps the body for the handler of %s when a guard reads it",
    async (path) => {
      using app = await start();
      const answer = await app.get(path, "", {
        method: "POST",
        body: "hello",
        headers: { "content-type": "text/plain" },
      });
      await expect(answer.text()).resolves.toBe("hello");
    },
  );

  it("refuses a guard that reads a JSON body that a parser took, rather than an empty one", async () => {
    using app = await start();
    const answer = await app.get("/json-first", "", {
      method: "POST",
      body: '{"amount":1}',
      headers: { "content-type": "application/json" },
    });
    expect(answer.status).toBe(500);
    await expect(answer.text()).resolves.not.toContain("ran");
  });

  it.each([
    ["does not use the cookie at a login guard next to a token", "/chain", 401, ""],
    ["hands the token caller to the handler behind the session middleware", "/kept", 200, "bob"],
  ])("%s", async (_name, path, status, body) => {
    using app = await start();
    const token = await app.issuer.token({ sub: "bob", aud: [app.issuer.clientId] });
    const answer = await app.get(path, await app.cookie(), {
      headers: { authorization: `Bearer ${token}` },
    });
    expect([answer.status, await answer.text()]).toEqual([status, body]);
  });

  it("passes a failure to the error handler", async () => {
    using app = await start();
    await expect((await app.get("/broken")).text()).resolves.toBe("caught secret");
  });
});
