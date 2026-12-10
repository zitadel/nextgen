import { describe, expect, it, vi } from "vitest";

import { parseDsn, relaySentry, type SentryRelay } from "./sentry-relay";

const DSN = "https://f74fa98fe391dc50a7894b7c616f46cb@o919045.ingest.us.sentry.io/4512578674819072";

function relay(answer = new Response(null, { status: 200 })) {
  const fetch = vi.fn(async () => answer);
  const runtime: SentryRelay = {
    project: parseDsn(DSN),
    fetch: fetch as unknown as typeof globalThis.fetch,
  };
  return { runtime, fetch };
}

function envelope(dsn: string, method = "POST") {
  const body = `${JSON.stringify({ event_id: "e1", dsn, sent_at: "2026-12-10T00:00:00Z" })}\n{"type":"event"}\n{"message":"boom"}\n`;
  return new Request("https://cloud.example/telemetry/sentry", {
    method,
    headers: {
      "content-type": "text/plain;charset=UTF-8",
      "user-agent": "Mozilla/5.0",
      "x-forwarded-for": "203.0.113.7",
      "x-real-ip": "203.0.113.7",
    },
    body: method === "GET" ? undefined : body,
  });
}

describe("parseDsn", () => {
  it("reads a DSN's key, host and project", () => {
    expect(parseDsn(DSN)).toEqual({
      host: "o919045.ingest.us.sentry.io",
      projectId: "4512578674819072",
      publicKey: "f74fa98fe391dc50a7894b7c616f46cb",
    });
  });

  it.each([
    ["nothing", undefined],
    ["no key", "https://o1.ingest.sentry.io/2"],
    ["plain http", "http://key@o1.ingest.sentry.io/2"],
    ["no project", "https://key@o1.ingest.sentry.io/"],
    ["not a URL", "key"],
  ])("refuses %s", (_, dsn) => {
    expect(parseDsn(dsn)).toBeUndefined();
  });
});

describe("relaySentry", () => {
  it("forwards the envelope to the project's ingest, without the visitor's address", async () => {
    const { runtime, fetch } = relay();
    const request = envelope(DSN);
    const sent = new Uint8Array(await request.clone().arrayBuffer());

    const response = await relaySentry(request, runtime);

    expect(response.status).toBe(200);
    const [url, init] = fetch.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe("https://o919045.ingest.us.sentry.io/api/4512578674819072/envelope/");
    expect(init.body).toEqual(sent);
    const headers = new Headers(init.headers);
    expect(headers.get("content-type")).toBe("application/x-sentry-envelope");
    expect(headers.get("user-agent")).toBe("Mozilla/5.0");
    expect(headers.get("x-forwarded-for")).toBeNull();
    expect(headers.get("x-real-ip")).toBeNull();
  });

  it.each([
    ["another key", DSN.replace("f74f", "0000")],
    ["another project", DSN.replace(/\d+$/, "1")],
    ["another host", DSN.replace("o919045.ingest.us.sentry.io", "evil.example")],
  ])("refuses an envelope for %s, so it is no open proxy", async (_, dsn) => {
    const { runtime, fetch } = relay();
    const response = await relaySentry(envelope(dsn), runtime);
    expect(response.status).toBe(400);
    expect(fetch).not.toHaveBeenCalled();
  });

  it("refuses a body that is no envelope", async () => {
    const { runtime, fetch } = relay();
    const request = new Request("https://cloud.example/telemetry/sentry", {
      method: "POST",
      body: "hello",
    });
    expect((await relaySentry(request, runtime)).status).toBe(400);
    expect(fetch).not.toHaveBeenCalled();
  });

  it("answers 404 when off or for anything but a POST", async () => {
    const { runtime, fetch } = relay();
    expect((await relaySentry(envelope(DSN), { ...runtime, project: undefined })).status).toBe(404);
    expect((await relaySentry(envelope(DSN, "GET"), runtime)).status).toBe(404);
    expect(fetch).not.toHaveBeenCalled();
  });

  it("passes Sentry's rate limits on, so the SDK backs off", async () => {
    const { runtime } = relay(
      new Response(null, {
        status: 429,
        headers: {
          "retry-after": "60",
          "x-sentry-rate-limits": "60:error:organization",
          "set-cookie": "x",
        },
      }),
    );
    const response = await relaySentry(envelope(DSN), runtime);
    expect(response.status).toBe(429);
    expect(response.headers.get("retry-after")).toBe("60");
    expect(response.headers.get("x-sentry-rate-limits")).toBe("60:error:organization");
    expect(response.headers.get("set-cookie")).toBeNull();
  });

  it("answers 502 when Sentry cannot be reached", async () => {
    const fetch = vi.fn(async () => {
      throw new Error("down");
    });
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    const response = await relaySentry(envelope(DSN), {
      project: parseDsn(DSN),
      fetch: fetch as unknown as typeof globalThis.fetch,
    });
    expect(response.status).toBe(502);
    warn.mockRestore();
  });
});
