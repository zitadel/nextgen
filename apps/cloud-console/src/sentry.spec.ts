import type { Event } from "@sentry/browser";
import { afterEach, describe, expect, it, vi } from "vitest";

const sdk = vi.hoisted(() => ({
  init: vi.fn(),
  browserTracingIntegration: vi.fn(() => ({ name: "BrowserTracing" })),
  replayIntegration: vi.fn((options: object) => ({ name: "Replay", options })),
}));
vi.mock("@sentry/browser", () => sdk);

const ORIGIN = "https://preview.zitadel.com";
const SETTINGS = {
  dsn: "https://key@o1.ingest.us.sentry.io/2",
  env: "production",
  version: "3d325654cd2808c07d8a6b6cfb83a70bef96134b",
};

async function load(webdriver = false, path = "/console/projects") {
  vi.resetModules();
  vi.stubGlobal("navigator", { webdriver });
  vi.stubGlobal("window", {
    location: { origin: ORIGIN, pathname: path, href: `${ORIGIN}${path}` },
  });
  return import("./sentry");
}

afterEach(() => {
  vi.unstubAllGlobals();
  sdk.init.mockReset();
});

describe("startSentry", () => {
  it("starts once with a DSN", async () => {
    const sentry = await load();
    expect(sentry.startSentry(SETTINGS)).toBe(true);
    expect(sentry.startSentry(SETTINGS)).toBe(true);
    expect(sdk.init).toHaveBeenCalledOnce();
  });

  it.each([
    ["no DSN", { ...SETTINGS, dsn: "" }, false],
    ["a script driving the browser", SETTINGS, true],
  ])("stays off with %s", async (_, settings, webdriver) => {
    const sentry = await load(webdriver);
    expect(sentry.startSentry(settings)).toBe(false);
    expect(sdk.init).not.toHaveBeenCalled();
  });
});

describe("sentryOptions", () => {
  it("sends through the cloud's own origin, and collects no personal data", async () => {
    const { sentryOptions } = await load();
    const options = sentryOptions(SETTINGS);
    expect(options).toMatchObject({
      dsn: SETTINGS.dsn,
      environment: "production",
      release: "3d325654cd28",
      tunnel: "/telemetry/sentry",
      dataCollection: {
        userInfo: false,
        cookies: false,
        httpHeaders: false,
        httpBodies: [],
        urlQueryParams: false,
      },
      propagateTraceparent: true,
    });
    expect(sdk.replayIntegration).toHaveBeenCalledWith(
      expect.objectContaining({
        maskAllText: true,
        maskAllInputs: true,
        blockAllMedia: true,
        networkDetailAllowUrls: [],
      }),
    );
  });

  it("propagates the trace to the server's paths only", async () => {
    const { sentryOptions } = await load();
    const [target] = sentryOptions(SETTINGS).tracePropagationTargets as [RegExp];
    expect(target.test("/api/v1/users")).toBe(true);
    expect(target.test("/oauth/token")).toBe(true);
    expect(target.test("/cloud/api/account/ensure")).toBe(false);
    expect(target.test("/telemetry/sentry")).toBe(false);
  });

  it("drops every event of the invitation page", async () => {
    const { sentryOptions } = await load(false, "/console/invitations/accept");
    const beforeSend = sentryOptions(SETTINGS).beforeSend as (e: Event) => Event | null;
    expect(beforeSend({ message: "boom" })).toBeNull();
  });

  it("drops queries and ids from events", async () => {
    const { sentryOptions } = await load();
    const beforeSend = sentryOptions(SETTINGS).beforeSend as (e: Event) => Event | null;
    const id = "user_01JDZ8K3Q7M2X9V4T6B1N5R8PW";
    const event = beforeSend({
      transaction: `/console/users/${id}`,
      request: { url: `${ORIGIN}/console/users/${id}?q=jane@example.com` },
      exception: {
        values: [
          {
            value: `GET /api/v1/users?filter=email:jane@example.com failed`,
            stacktrace: { frames: [{ filename: `${ORIGIN}/console/assets/a.js?v=1` }] },
          },
        ],
      },
      breadcrumbs: [
        { category: "navigation", data: { from: "/console?x=1", to: `/console/users/${id}#t` } },
      ],
    });
    expect(event).toMatchObject({
      transaction: "/console/users/user_*",
      request: { url: `${ORIGIN}/console/users/user_*` },
      exception: {
        values: [
          {
            value: "GET /api/v1/users failed",
            stacktrace: { frames: [{ filename: `${ORIGIN}/console/assets/a.js` }] },
          },
        ],
      },
      breadcrumbs: [{ data: { from: "/console", to: "/console/users/user_*" } }],
    });
  });

  it("drops console breadcrumbs and scrubs the others", async () => {
    const { sentryOptions } = await load();
    const beforeBreadcrumb = sentryOptions(SETTINGS).beforeBreadcrumb as (
      b: object,
    ) => object | null;
    expect(beforeBreadcrumb({ category: "console", message: "jane@example.com" })).toBeNull();
    expect(beforeBreadcrumb({ category: "fetch", data: { url: "/api/v1/users?q=jane" } })).toEqual({
      category: "fetch",
      data: { url: "/api/v1/users" },
    });
  });

  it("drops the query attributes and ids of spans", async () => {
    const { sentryOptions } = await load();
    const beforeSendSpan = sentryOptions(SETTINGS).beforeSendSpan as (s: object) => object;
    const span = beforeSendSpan({
      name: "GET /api/v1/variables/SMTP_PASSWORD?x=1",
      attributes: {
        "http.query": "?x=1",
        "url.full": `${ORIGIN}/api/v1/variables/SMTP_PASSWORD?x=1`,
      },
    });
    expect(span).toEqual({
      name: "GET /api/v1/variables/*",
      attributes: { "url.full": `${ORIGIN}/api/v1/variables/*` },
    });
  });
});

describe("routes", () => {
  it("names a path by the route the console matched, or masks its ids", async () => {
    const { routeOf, trackRoute } = await load();
    trackRoute("/console/users/$userId", "/console/users/u1");
    expect(routeOf("/console/users/u1")).toBe("/console/users/$userId");
    expect(routeOf("/console/projects/proj_0f9c2b6e-1d3a-4b5c-8e7f-0a1b2c3d4e5f")).toBe(
      "/console/projects/proj_*",
    );
  });
});

describe("withoutReplayDetail", () => {
  it("drops console breadcrumbs and scrubs the URLs of the rest", async () => {
    const { withoutReplayDetail } = await load();
    expect(
      withoutReplayDetail({
        type: 5,
        data: { tag: "breadcrumb", payload: { category: "console" } },
      }),
    ).toBeNull();
    expect(
      withoutReplayDetail({
        type: 5,
        data: {
          tag: "performanceSpan",
          payload: { description: "https://x.example/a.js?token=t" },
        },
      }),
    ).toEqual({
      type: 5,
      data: { tag: "performanceSpan", payload: { description: "https://x.example/a.js" } },
    });
    const snapshot = { type: 2, data: { node: "<p>?x</p>" } };
    expect(withoutReplayDetail(snapshot)).toBe(snapshot);
  });
});

describe("withoutQueriesIn", () => {
  it("keeps a stack frame's closing parenthesis and a sentence's question mark", async () => {
    const { withoutQueriesIn } = await load();
    expect(withoutQueriesIn("at f (https://host/app.js?v=1:2:3)")).toBe(
      "at f (https://host/app.js)",
    );
    expect(withoutQueriesIn("Retry?")).toBe("Retry?");
    expect(withoutQueriesIn("session 0f9c2b6e-1d3a-4b5c-8e7f-0a1b2c3d4e5f expired")).toBe(
      "session * expired",
    );
  });
});
