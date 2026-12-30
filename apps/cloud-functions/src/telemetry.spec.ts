import { describe, expect, it, vi } from "vitest";

import { relayMixpanel, type TelemetryRelay } from "./telemetry";

/** A CLI event as Mixpanel's Node library sends it: base64 JSON in a form body. */
const CLI_EVENT = {
  event: "cli_command_started",
  properties: { token: "tok", time: 1, distinct_id: "hash", $insert_id: "i1", command: "deploy" },
};

function relay() {
  const fetch = vi.fn(
    async () => new Response("1", { status: 200, headers: { "content-type": "text/plain" } }),
  );
  const runtime: TelemetryRelay = {
    mixpanelOrigin: "https://api-eu.mixpanel.com",
    fetch: fetch as unknown as typeof globalThis.fetch,
  };
  return { runtime, fetch };
}

function trackRequest(events: unknown, query = "?ip=0&verbose=1") {
  return new Request(`https://cloud.example/telemetry/mixpanel/track${query}`, {
    method: "POST",
    headers: { "content-type": "application/x-www-form-urlencoded" },
    body: new URLSearchParams({ data: Buffer.from(JSON.stringify(events)).toString("base64") }),
  });
}

describe("relayMixpanel", () => {
  it("forwards an event to Mixpanel and answers with Mixpanel's status and body", async () => {
    const { runtime, fetch } = relay();
    const request = trackRequest([CLI_EVENT]);
    const body = await request.clone().text();
    const response = await relayMixpanel(request, "track", runtime);

    expect(response.status).toBe(200);
    expect(await response.text()).toBe("1");
    const [url, init] = fetch.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe("https://api-eu.mixpanel.com/track?ip=0&verbose=1");
    expect(init.method).toBe("POST");
    expect(init.body).toBe(body);
    expect(new Headers(init.headers).get("content-type")).toBe("application/x-www-form-urlencoded");
    expect(fetch).toHaveBeenCalledTimes(1);
  });

  it("forwards an event that the CLI sends in the query", async () => {
    const { runtime, fetch } = relay();
    const data = Buffer.from(JSON.stringify(CLI_EVENT)).toString("base64");
    const query = new URLSearchParams({ ip: "0", verbose: "0", data });
    for (const path of ["track", "engage"]) {
      await relayMixpanel(
        new Request(`https://cloud.example/telemetry/mixpanel/${path}?${query}`),
        path,
        runtime,
      );
      const [url] = fetch.mock.lastCall as unknown as [string];
      expect(url.split("?")[0]).toBe(`https://api-eu.mixpanel.com/${path}`);
      expect(Object.fromEntries(new URL(url).searchParams)).toEqual({
        ip: "0",
        verbose: "0",
        data,
      });
    }
  });

  it("forwards only the query parameters our senders use", async () => {
    const { runtime, fetch } = relay();
    await relayMixpanel(trackRequest([CLI_EVENT], "?ip=0&other=1&more="), "track", runtime);
    const [url] = fetch.mock.calls[0] as unknown as [string];
    expect(url).toBe("https://api-eu.mixpanel.com/track?ip=0");
  });

  it("answers 404 for any other Mixpanel path without asking Mixpanel", async () => {
    const { runtime, fetch } = relay();
    for (const path of ["", "decide", "track/", "track/../decide", "api/query"]) {
      const response = await relayMixpanel(trackRequest([CLI_EVENT]), path, runtime);
      expect(response.status, path).toBe(404);
    }
    expect(fetch).not.toHaveBeenCalled();
  });

  it("answers as plain text, whatever type Mixpanel names", async () => {
    const { runtime, fetch } = relay();
    for (const type of ["application/json", "image/gif", ""]) {
      fetch.mockResolvedValueOnce(
        new Response("1", { headers: type ? { "content-type": type } : {} }),
      );
      const response = await relayMixpanel(trackRequest([CLI_EVENT]), "track", runtime);
      expect(response.headers.get("content-type"), type).toBe("text/plain; charset=utf-8");
      expect(response.headers.get("x-content-type-options"), type).toBe("nosniff");
    }
  });

  it("follows no redirect", async () => {
    const { runtime, fetch } = relay();
    await relayMixpanel(trackRequest([CLI_EVENT]), "track", runtime);
    const [, init] = fetch.mock.calls[0] as unknown as [string, RequestInit];
    expect(init.redirect).toBe("error");
  });

  it("passes the sender's User-Agent on to Mixpanel, and no address", async () => {
    const { runtime, fetch } = relay();
    const request = trackRequest([CLI_EVENT]);
    request.headers.set("user-agent", "zitadel-cli/1.0.0");
    request.headers.set("x-forwarded-for", "203.0.113.7");
    await relayMixpanel(request, "track", runtime);
    const [, init] = fetch.mock.calls[0] as unknown as [string, RequestInit];
    const headers = new Headers(init.headers);
    expect(headers.get("user-agent")).toBe("zitadel-cli/1.0.0");
    expect(headers.get("x-forwarded-for")).toBeNull();
  });

  it("answers 502 when Mixpanel cannot be reached", async () => {
    const { runtime, fetch } = relay();
    fetch.mockRejectedValueOnce(new Error("down"));
    const response = await relayMixpanel(trackRequest([CLI_EVENT]), "track", runtime);
    expect(response.status).toBe(502);
  });
});
