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
  it("forwards the request to Mixpanel unchanged and answers with Mixpanel's answer", async () => {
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
