import { describe, expect, it, vi } from "vitest";

import { relayRum, rumIntakeOrigin } from "./rum-relay";

const INTAKE = "https://browser-intake-datadoghq.eu";
const QUERY = "?ddsource=browser&dd-api-key=pub&dd-evp-encoding=deflate&_dd.api=fetch";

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
  it("forwards a RUM batch to the intake with its query and bytes, and answers with its status", async () => {
    const fetch = vi.fn(async () => new Response("{}", { status: 202 }));

    const response = await relayRum(rumRequest(), "api/v2/rum", { intakeOrigin: INTAKE, fetch });

    expect(response.status).toBe(202);
    expect(fetch).toHaveBeenCalledOnce();
    const [url, init] = fetch.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe(`${INTAKE}/api/v2/rum${QUERY}`);
    expect(init.method).toBe("POST");
    expect(new Uint8Array(init.body as ArrayBuffer)).toEqual(new Uint8Array([1, 2, 3]));
  });

  it("passes on the body's type and the User-Agent, never the address or the cookie", async () => {
    const fetch = vi.fn(async () => new Response(null, { status: 202 }));

    await relayRum(rumRequest(), "api/v2/rum", { intakeOrigin: INTAKE, fetch });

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

    const response = await relayRum(request, path, { intakeOrigin: INTAKE, fetch });

    expect(response.status).toBe(404);
    expect(fetch).not.toHaveBeenCalled();
  });

  it("answers 404 while no Datadog site is set", async () => {
    const fetch = vi.fn();

    const response = await relayRum(rumRequest(), "api/v2/rum", { intakeOrigin: undefined, fetch });

    expect(response.status).toBe(404);
    expect(fetch).not.toHaveBeenCalled();
  });

  it("answers 502 when Datadog cannot be reached", async () => {
    const fetch = vi.fn(async () => {
      throw new TypeError("fetch failed");
    });

    const response = await relayRum(rumRequest(), "api/v2/rum", { intakeOrigin: INTAKE, fetch });

    expect(response.status).toBe(502);
  });
});

describe("rumIntakeOrigin", () => {
  it("names the browser intake of DD_SITE", () => {
    expect(rumIntakeOrigin({ DD_SITE: "datadoghq.eu" })).toBe(INTAKE);
  });

  it("is undefined without DD_SITE", () => {
    expect(rumIntakeOrigin({})).toBeUndefined();
  });
});
