import { describe, expect, it, vi } from "vitest";

import {
  intakeHost,
  mirrorFromEnv,
  mixpanelEvents,
  type ProductAnalyticsMirror,
  relayMixpanel,
  type TelemetryRelay,
  toServerSideEvent,
} from "./telemetry";

const MIRROR: ProductAnalyticsMirror = {
  endpoint: "https://browser-intake-datadoghq.eu/api/v2/prodlytics",
  apiKey: "key",
  applicationId: "app",
  tokens: new Set(["tok"]),
};

/** A CLI event as Mixpanel's Node library sends it: base64 JSON in a form body. */
const CLI_EVENT = {
  event: "cli_command_started",
  properties: {
    token: "tok",
    time: 1,
    distinct_id: "hash",
    $user_id: "hash",
    $device_id: "install",
    $insert_id: "i1",
    command: "deploy",
  },
};

/** A service ping as the server sends it (internal/serviceping): no person and no install. */
const SERVICE_PING = {
  event: "service_ping",
  properties: { token: "tok", time: 1, $insert_id: "p1", ip: 0, version: "v1.2.3" },
};

function relay(mirror?: ProductAnalyticsMirror) {
  const tasks: (() => Promise<void>)[] = [];
  const fetch = vi.fn(async (input: string | URL | Request) =>
    new URL(String(input)).host === "api-eu.mixpanel.com"
      ? new Response("1", { status: 200, headers: { "content-type": "text/plain" } })
      : new Response("{}", { status: 202 }),
  );
  const runtime: TelemetryRelay = {
    mixpanelOrigin: "https://api-eu.mixpanel.com",
    mirror,
    fetch: fetch as unknown as typeof globalThis.fetch,
    defer: (task) => tasks.push(task),
  };
  return { runtime, fetch, tasks };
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
    const { runtime, fetch, tasks } = relay();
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
    // No mirror: nothing else is sent, now or later.
    expect(tasks).toHaveLength(0);
    expect(fetch).toHaveBeenCalledTimes(1);
  });

  it("copies each tracked event to Product Analytics after answering, with the key", async () => {
    const { runtime, fetch, tasks } = relay(MIRROR);
    await relayMixpanel(
      trackRequest([CLI_EVENT, { ...CLI_EVENT, event: "cli_command_completed" }]),
      "track",
      runtime,
    );

    expect(fetch).toHaveBeenCalledTimes(1);
    expect(tasks).toHaveLength(1);
    await tasks[0]?.();
    const copies = fetch.mock.calls.slice(1) as unknown as [string, RequestInit][];
    expect(copies.map(([url]) => url)).toEqual([MIRROR.endpoint, MIRROR.endpoint]);
    expect(new Headers(copies[0]?.[1].headers).get("dd-api-key")).toBe("key");
    expect(copies.map(([, init]) => JSON.parse(String(init.body)).event.name)).toEqual([
      "cli_command_started",
      "cli_command_completed",
    ]);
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

  it("copies only events of the listed projects, at most a batch's worth", async () => {
    const { runtime, fetch, tasks } = relay(MIRROR);
    const other = { ...CLI_EVENT, properties: { ...CLI_EVENT.properties, token: "someone-else" } };
    const tokenless = { event: "e", properties: { $device_id: "d" } };
    const many = Array.from({ length: 60 }, () => CLI_EVENT);
    await relayMixpanel(trackRequest([other, tokenless, SERVICE_PING, ...many]), "track", runtime);
    await tasks[0]?.();
    // One forward to Mixpanel, then 50 copies: the service ping names no one.
    expect(fetch).toHaveBeenCalledTimes(1 + 50);
  });

  it("copies nothing but tracked events", async () => {
    const { runtime, tasks } = relay(MIRROR);
    const engage = new Request("https://cloud.example/telemetry/mixpanel/engage", {
      method: "POST",
      headers: { "content-type": "application/x-www-form-urlencoded" },
      body: new URLSearchParams({ data: "[]" }),
    });
    await relayMixpanel(engage, "engage", runtime);
    expect(tasks).toHaveLength(0);
  });

  it("answers 502 when Mixpanel cannot be reached, and still copies", async () => {
    const { runtime, fetch, tasks } = relay(MIRROR);
    fetch.mockRejectedValueOnce(new Error("down"));
    const response = await relayMixpanel(trackRequest([CLI_EVENT]), "track", runtime);
    expect(response.status).toBe(502);
    expect(tasks).toHaveLength(1);
  });

  it("drops a copy that fails without telling the sender", async () => {
    const { runtime, fetch, tasks } = relay(MIRROR);
    const warn = vi.spyOn(console, "warn").mockImplementation(() => undefined);
    await relayMixpanel(trackRequest([CLI_EVENT]), "track", runtime);
    fetch.mockResolvedValueOnce(new Response("", { status: 403 }));
    await expect(tasks[0]?.()).resolves.toBeUndefined();
    expect(warn).toHaveBeenCalledWith("telemetry relay: 1 of 1 Product Analytics copies failed");
    warn.mockRestore();
  });
});

describe("mixpanelEvents", () => {
  it("reads the console's form body, whose data is plain JSON", () => {
    const body = new URLSearchParams({
      data: JSON.stringify([{ event: "viewed_page", properties: {} }]),
    });
    expect(
      mixpanelEvents(
        new URLSearchParams("ip=0"),
        body.toString(),
        "application/x-www-form-urlencoded",
      ),
    ).toEqual([{ event: "viewed_page", properties: {} }]);
  });

  it("reads the service ping's JSON body", () => {
    const body = JSON.stringify([SERVICE_PING]);
    expect(mixpanelEvents(new URLSearchParams("ip=0"), body, "application/json")).toHaveLength(1);
  });

  it("reads a single event from the query", () => {
    const data = Buffer.from(JSON.stringify({ event: "e", properties: {} })).toString("base64");
    expect(mixpanelEvents(new URLSearchParams({ data }), undefined, null)).toEqual([
      { event: "e", properties: {} },
    ]);
  });

  it("yields nothing for a body it cannot read", () => {
    expect(
      mixpanelEvents(new URLSearchParams(), "data=%%%", "application/x-www-form-urlencoded"),
    ).toEqual([]);
    expect(mixpanelEvents(new URLSearchParams(), "not json", "text/plain")).toEqual([]);
  });
});

describe("toServerSideEvent", () => {
  it("names the person by the user hash and keeps the rest without Mixpanel's own fields", () => {
    expect(toServerSideEvent(CLI_EVENT, "app")).toEqual({
      type: "server",
      application: { id: "app" },
      event: { name: "cli_command_started" },
      usr: { id: "hash" },
      device_id: "install",
      insert_id: "i1",
      command: "deploy",
    });
  });

  it("falls back to the device id, then distinct_id, and skips an event that names no one", () => {
    expect(toServerSideEvent({ event: "e", properties: { $device_id: "d" } }, "app")?.usr.id).toBe(
      "d",
    );
    expect(toServerSideEvent({ event: "e", properties: { distinct_id: "x" } }, "app")?.usr.id).toBe(
      "x",
    );
    expect(toServerSideEvent({ event: "e", properties: {} }, "app")).toBeUndefined();
    expect(toServerSideEvent(SERVICE_PING, "app")).toBeUndefined();
  });

  it("never lets a property overwrite the event's own fields", () => {
    const event = toServerSideEvent(
      { event: "e", properties: { $device_id: "d", type: "x", usr: "y" } },
      "app",
    );
    expect(event?.type).toBe("server");
    expect(event?.usr).toEqual({ id: "d" });
  });
});

describe("mirrorFromEnv", () => {
  it("is off until an application and its projects are named, and needs the key and site", () => {
    const all = {
      DATADOG_PRODUCT_ANALYTICS_APPLICATION_ID: " a ",
      DATADOG_PRODUCT_ANALYTICS_MIXPANEL_TOKENS: "p, d ,",
      DD_API_KEY: "k",
      DD_SITE: "datadoghq.eu",
    };
    expect(mirrorFromEnv({ ...all, DATADOG_PRODUCT_ANALYTICS_APPLICATION_ID: undefined })).toBe(
      undefined,
    );
    expect(mirrorFromEnv({ ...all, DATADOG_PRODUCT_ANALYTICS_MIXPANEL_TOKENS: " , " })).toBe(
      undefined,
    );
    expect(mirrorFromEnv({ ...all, DD_API_KEY: undefined })).toBeUndefined();
    expect(mirrorFromEnv(all)).toEqual({
      endpoint: "https://browser-intake-datadoghq.eu/api/v2/prodlytics",
      apiKey: "k",
      applicationId: "a",
      tokens: new Set(["p", "d"]),
    });
  });

  it("names each site's browser intake", () => {
    expect(intakeHost("datadoghq.eu")).toBe("browser-intake-datadoghq.eu");
    expect(intakeHost("datadoghq.com")).toBe("browser-intake-datadoghq.com");
    expect(intakeHost("us3.datadoghq.com")).toBe("browser-intake-us3-datadoghq.com");
  });
});
