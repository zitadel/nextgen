import { describe, expect, it, vi } from "vitest";

import { relayRum, rumIntakeFromEnv } from "./rum-relay";

const ORIGIN = "https://browser-intake-datadoghq.eu";
const INTAKE = { origin: ORIGIN, apiKey: "server-key" };
const QUERY = "?ddsource=browser&dd-api-key=placeholder&dd-evp-encoding=deflate&_dd.api=fetch";

function rumRequest(path = "api/v2/rum", init: RequestInit = {}) {
  return new Request(`https://preview.zitadel.com/telemetry/datadog/${path}${QUERY}`, {
    method: "POST",
    body: new Uint8Array([1, 2, 3]),
    headers: {
      "content-type": "text/plain;charset=UTF-8",
      "user-agent": "Mozilla/5.0",
      "x-forwarded-for": "203.0.113.7",
      "x-real-ip": "203.0.113.7",
      cookie: "session=secret",
    },
    ...init,
  });
}

describe("relayRum", () => {
  it("forwards a RUM batch with its bytes, signed with the server's key, and answers with its status", async () => {
    const fetch = vi.fn(async () => new Response("{}", { status: 202 }));

    const response = await relayRum(rumRequest(), "api/v2/rum", { intake: INTAKE, fetch });

    expect(response.status).toBe(202);
    expect(fetch).toHaveBeenCalledOnce();
    const [url, init] = fetch.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe(
      `${ORIGIN}/api/v2/rum?ddsource=browser&dd-api-key=server-key&dd-evp-encoding=deflate&_dd.api=fetch`,
    );
    expect(init.method).toBe("POST");
    expect(new Uint8Array(init.body as ArrayBuffer)).toEqual(new Uint8Array([1, 2, 3]));
  });

  it("passes on the body's type and the User-Agent, never the address or the cookie", async () => {
    const fetch = vi.fn(async () => new Response(null, { status: 202 }));

    await relayRum(rumRequest(), "api/v2/rum", { intake: INTAKE, fetch });

    const headers = new Headers(
      (fetch.mock.calls[0] as unknown as [string, RequestInit])[1].headers,
    );
    expect([...headers.keys()].sort()).toEqual(["content-type", "user-agent"]);
    expect(headers.get("user-agent")).toBe("Mozilla/5.0");
  });

  it.each([
    ["another intake path", rumRequest("api/v2/logs"), "api/v2/logs"],
    ["a path outside the intake", rumRequest("../admin"), "../admin"],
    ["a GET", rumRequest("api/v2/rum", { method: "GET", body: null }), "api/v2/rum"],
  ])("answers 404 to %s without calling Datadog", async (_, request, path) => {
    const fetch = vi.fn();

    const response = await relayRum(request, path, { intake: INTAKE, fetch });

    expect(response.status).toBe(404);
    expect(fetch).not.toHaveBeenCalled();
  });

  it("answers 404 while no Datadog key is set", async () => {
    const fetch = vi.fn();

    const response = await relayRum(rumRequest(), "api/v2/rum", { intake: undefined, fetch });

    expect(response.status).toBe(404);
    expect(fetch).not.toHaveBeenCalled();
  });

  it("logs a refused batch's status, never the key", async () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    const fetch = vi.fn(async () => new Response(null, { status: 403 }));

    const response = await relayRum(rumRequest(), "api/v2/rum", { intake: INTAKE, fetch });

    expect(response.status).toBe(403);
    expect(warn).toHaveBeenCalledWith("rum relay: the Datadog intake answered 403");
    expect(JSON.stringify(warn.mock.calls)).not.toContain("server-key");
    warn.mockRestore();
  });

  it("answers 502 when Datadog cannot be reached", async () => {
    const fetch = vi.fn(async () => {
      throw new TypeError("fetch failed");
    });

    const response = await relayRum(rumRequest(), "api/v2/rum", { intake: INTAKE, fetch });

    expect(response.status).toBe(502);
  });
});

describe("rumIntakeFromEnv", () => {
  const ON = { CONSOLE_DATADOG_RUM_APPLICATION_ID: "app" };

  it("is undefined while the console's RUM is off, whatever DD_API_KEY holds", () => {
    expect(rumIntakeFromEnv({ DD_API_KEY: "server-key" })).toBeUndefined();
    expect(
      rumIntakeFromEnv({ CONSOLE_DATADOG_RUM_APPLICATION_ID: " ", DD_API_KEY: "server-key" }),
    ).toBeUndefined();
  });

  it("names the browser intake of DD_SITE and the key DD_API_KEY holds", () => {
    expect(rumIntakeFromEnv({ ...ON, DD_SITE: "datadoghq.eu", DD_API_KEY: "server-key" })).toEqual(
      INTAKE,
    );
  });

  it("falls back to datadoghq.eu without DD_SITE, as the console does", () => {
    expect(rumIntakeFromEnv({ ...ON, DD_API_KEY: "server-key" })).toEqual(INTAKE);
  });

  it.each([[{ ...ON, DD_SITE: "datadoghq.eu" }], [ON]])(
    "is undefined without DD_API_KEY: %o",
    (env) => {
      expect(rumIntakeFromEnv(env)).toBeUndefined();
    },
  );
});
