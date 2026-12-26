import { createServer } from "node:http";
import type { AddressInfo } from "node:net";

import { nodeClientAddress, toNodeHandler } from "../../src/node/node-handler.ts";

async function serve(handler: (request: Request) => Promise<Response>) {
  const server = createServer(toNodeHandler(handler)).listen(0, "127.0.0.1");
  await new Promise((resolve) => server.once("listening", resolve));
  const url = `http://127.0.0.1:${(server.address() as AddressInfo).port}/a?b=1`;
  return { url, close: () => server.close() };
}

describe("toNodeHandler", () => {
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

  it("answers 500 without the reason when the handler fails", async () => {
    const app = await serve(async () => Promise.reject(new Error("secret")));
    const response = await fetch(app.url);
    expect(response.status).toBe(500);
    await expect(response.text()).resolves.toBe("");
    app.close();
  });
});
