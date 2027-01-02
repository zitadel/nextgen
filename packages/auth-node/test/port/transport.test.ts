import { createServer, type Server } from "node:http";
import type { AddressInfo } from "node:net";
import { Agent, fetch as undiciFetch } from "undici";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { createDefaultTransport, type ZitadelUndiciModule } from "../../src/port/transport.ts";

let server: Server;
let base: string;

beforeAll(async () => {
  server = createServer((request, response) => {
    if (request.url === "/redirect") {
      response.writeHead(302, { location: "/elsewhere" });
      response.end();
      return;
    }
    if (request.url === "/slow") {
      return;
    }
    let body = "";
    request.on("data", (chunk: Buffer) => {
      body += chunk.toString();
    });
    request.on("end", () => {
      response.writeHead(201, { "content-type": "text/plain", "x-echo": request.method ?? "" });
      response.end(`${request.headers.authorization ?? "none"}:${body}`);
    });
  });
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  base = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
});

afterAll(async () => {
  await new Promise<void>((resolve) => server.close(() => resolve()));
});

const present: () => Promise<ZitadelUndiciModule> = async () => ({
  fetch: undiciFetch as unknown as ZitadelUndiciModule["fetch"],
  Agent,
});
const absent: () => Promise<ZitadelUndiciModule> = () => Promise.reject(new Error("not installed"));

describe("createDefaultTransport", () => {
  it("sends the request with undici and keeps the status, headers and body", async () => {
    const transport = createDefaultTransport(present);
    const response = await transport(`${base}/token`, {
      method: "POST",
      headers: { authorization: "Bearer t" },
      body: "grant",
    });
    expect(response.status).toBe(201);
    expect(response.headers.get("x-echo")).toBe("POST");
    expect(await response.text()).toBe("Bearer t:grant");
  });

  it("follows no redirect when the caller asks for manual", async () => {
    const transport = createDefaultTransport(present);
    const response = await transport(`${base}/redirect`, { redirect: "manual" });
    expect(response.status).toBe(302);
    expect(response.headers.get("location")).toBe("/elsewhere");
  });

  it("refuses a redirect when the caller asks for error", async () => {
    const transport = createDefaultTransport(present);
    await expect(transport(`${base}/redirect`, { redirect: "error" })).rejects.toThrow();
  });

  it("stops the call when the caller's signal aborts", async () => {
    const transport = createDefaultTransport(present);
    await expect(transport(`${base}/slow`, { signal: AbortSignal.timeout(50) })).rejects.toThrow();
  });

  it("builds the agent with HTTP/2 negotiation switched on", async () => {
    const seen: unknown[] = [];
    class Recording extends Agent {
      constructor(options: { readonly allowH2: boolean }) {
        super(options);
        seen.push(options);
      }
    }
    const transport = createDefaultTransport(async () => ({
      fetch: undiciFetch as unknown as ZitadelUndiciModule["fetch"],
      Agent: Recording,
    }));
    await transport(`${base}/token`, { method: "POST", body: "x" });
    expect(seen).toEqual([{ allowH2: true }]);
  });

  it("uses the runtime's own fetch when undici is not installed", async () => {
    const transport = createDefaultTransport(absent);
    const response = await transport(`${base}/token`, { method: "POST", body: "plain" });
    expect(response.status).toBe(201);
    expect(await response.text()).toBe("none:plain");
  });
});
