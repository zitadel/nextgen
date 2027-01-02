import { createServer } from "node:http";
import type { AddressInfo } from "node:net";

import { ZitadelProjectId } from "../src/identifier/identifier.ts";
import { ZitadelSecret } from "../src/credential/credential.ts";
import { ZitadelHostedSession } from "../src/session/sources.ts";
import { application } from "./fixture.ts";

// The session API is not part of the mock server.
async function api(): Promise<AsyncDisposable & { readonly url: string }> {
  let ended = false;
  const http = createServer((request, response) => {
    const known = !ended && request.headers.cookie?.includes("zitadel_session=good") === true;
    if (known && request.method === "DELETE") {
      ended = true;
      response.writeHead(204).end();
      return;
    }
    response.writeHead(known ? 200 : 401, { "content-type": "application/json" });
    const body = request.url?.endsWith("/csrf")
      ? { csrf_token: "c" }
      : { user_id: "ada", session_id: "s1", project_id: "p1" };
    response.end(JSON.stringify(known ? body : {}));
  });
  await new Promise<void>((done) => http.listen(0, "127.0.0.1", done));
  return {
    url: `http://127.0.0.1:${(http.address() as AddressInfo).port}`,
    async [Symbol.asyncDispose]() {
      http.closeAllConnections();
      await new Promise((done) => http.close(done));
    },
  };
}

// An application with the three variables of the hosted login and nothing else.
async function hosted() {
  const server = await api();
  const app = await application(
    server.url,
    {},
    {
      clientId: undefined,
      clientSecret: undefined,
      redirectUrl: undefined,
      secrets: undefined,
      lifetime: undefined,
      projectId: ZitadelProjectId.from("p1"),
      projectSecret: ZitadelSecret.from("s".repeat(32)),
    },
  );
  app.protect("/orders", app.auth.guards.login());
  const signedIn = { cookie: "zitadel_session_p1=good", "sec-fetch-site": "same-origin" };
  const call = (path: string, headers: Record<string, string> = {}, method = "GET") =>
    fetch(`${app.url}${path}`, {
      headers: { accept: "text/html", ...headers },
      method,
      redirect: "manual",
    });
  return {
    call,
    signedIn,
    async [Symbol.asyncDispose]() {
      await app[Symbol.asyncDispose]();
      await server[Symbol.asyncDispose]();
    },
  };
}

describe("the hosted login", () => {
  it("sends a visitor to the login page of the application", async () => {
    await using app = await hosted();
    const response = await app.call("/orders");
    expect(response.headers.get("location")).toBe("/login?next=%2Forders");
  });

  it("names the signed-in user", async () => {
    await using app = await hosted();
    await expect((await app.call("/orders", app.signedIn)).text()).resolves.toBe("ada");
  });

  it("copies the session of the server through the proxy", async () => {
    await using app = await hosted();
    const path = "/__nextgen/api/v1/projects/p1/sessions/me";
    const response = await app.call(path, { cookie: "zitadel_session=good" });
    expect(response.headers.getSetCookie()[0]).toMatch(/^zitadel_session_p1=good; /);
  });

  it("ends the session on logout", async () => {
    await using app = await hosted();
    const response = await app.call("/auth/logout", app.signedIn, "POST");
    expect(response.status).toBe(303);
    expect((await app.call("/orders", app.signedIn)).status).toBe(302);
  });
});

describe("a hosted session", () => {
  it("asks the server who the user is", async () => {
    await using server = await api();
    const hosted = new ZitadelHostedSession({
      projectId: ZitadelProjectId.from("p1"),
      projectSecret: ZitadelSecret.from("s".repeat(32)),
      fetch,
    });
    await using app = await application(server.url, { sessionSource: hosted });
    app.protect("/orders", app.auth.guards.login());
    const headers = { cookie: "zitadel_session_p1=good" };
    const response = await fetch(`${app.url}/orders`, { headers, redirect: "manual" });
    await expect(response.text()).resolves.toBe("ada");
  });
});
