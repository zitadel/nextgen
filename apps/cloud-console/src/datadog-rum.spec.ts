import type { RumEvent } from "@datadog/browser-rum-slim";
import { afterEach, describe, expect, it, vi } from "vitest";

const sdk = vi.hoisted(() => ({ init: vi.fn(), startView: vi.fn(), addError: vi.fn() }));
vi.mock("@datadog/browser-rum-slim", () => ({ datadogRum: sdk }));

const ORIGIN = "https://preview.zitadel.com";
const SETTINGS = {
  applicationId: "app",
  site: "datadoghq.eu",
  env: "production",
  version: "3d325654cd2808c07d8a6b6cfb83a70bef96134b",
};

async function load(webdriver = false) {
  vi.resetModules();
  vi.stubGlobal("navigator", { webdriver });
  vi.stubGlobal("window", { location: { origin: ORIGIN } });
  return import("./datadog-rum");
}

afterEach(() => {
  vi.unstubAllGlobals();
  sdk.init.mockReset();
  sdk.startView.mockReset();
  sdk.addError.mockReset();
});

describe("startDatadogRum", () => {
  it("starts once with an application id, and names each view after its route", async () => {
    const rum = await load();

    expect(rum.startDatadogRum(SETTINGS)).toBe(true);
    expect(rum.startDatadogRum(SETTINGS)).toBe(true);
    rum.trackRoute("/console/users/$userId", "/console/users/u1");
    rum.trackRoute("/console/users/$userId", "/console/users/u1");
    rum.trackRoute("/console/users/$userId", "/console/users/u2");
    rum.trackRoute("/console/projects", "/console/projects");

    expect(sdk.init).toHaveBeenCalledOnce();
    expect(sdk.startView).toHaveBeenCalledTimes(3);
    expect(sdk.startView).toHaveBeenLastCalledWith({ name: "/console/projects" });
    rum.trackRoute("/console/users/$userId", "/console/users/u2");
    expect(sdk.startView).toHaveBeenLastCalledWith({ name: "/console/users/$userId" });
  });

  it.each([
    ["no application id", { ...SETTINGS, applicationId: "" }, false],
    ["a script driving the browser", SETTINGS, true],
  ])("stays off with %s, and tracks no view", async (_, settings, webdriver) => {
    const rum = await load(webdriver);

    expect(rum.startDatadogRum(settings)).toBe(false);
    rum.trackRoute("/console/users", "/console/users");

    expect(sdk.init).not.toHaveBeenCalled();
    expect(sdk.startView).not.toHaveBeenCalled();
  });
});

describe("rumConfiguration", () => {
  it("sends through the cloud's own origin, every session, without replay or anonymous id", async () => {
    const { rumConfiguration } = await load();

    const config = rumConfiguration(SETTINGS, ORIGIN);

    expect(config).toMatchObject({
      service: "zitadel.console",
      env: "production",
      version: "3d325654cd28",
      site: "datadoghq.eu",
      sessionSampleRate: 100,
      sessionReplaySampleRate: 0,
      trackViewsManually: true,
      trackAnonymousUser: false,
      enablePrivacyForActionName: true,
      clientToken: "signed-by-relay",
    });
    const proxy = config.proxy as (options: { path: string; parameters: string }) => string;
    expect(proxy({ path: "/api/v2/rum", parameters: "ddsource=browser" })).toBe(
      `${ORIGIN}/telemetry/datadog/api/v2/rum?ddsource=browser`,
    );
  });

  it("traces the server's calls on the same origin only", async () => {
    const { rumConfiguration } = await load();
    const [{ match, propagatorTypes }] = rumConfiguration(SETTINGS, ORIGIN).allowedTracingUrls as [
      { match: (url: string) => boolean; propagatorTypes: string[] },
    ];

    expect(propagatorTypes).toEqual(["tracecontext"]);

    expect(match(`${ORIGIN}/api/v1/users`)).toBe(true);
    expect(match(`${ORIGIN}/oauth/token`)).toBe(true);
    expect(match(`${ORIGIN}/cloud/api/account/ensure`)).toBe(false);
    expect(match(`${ORIGIN}/telemetry/datadog/api/v2/rum`)).toBe(false);
    expect(match("https://api.stripe.com/api/v1")).toBe(false);
    expect(match(`${ORIGIN}.evil.example/api/x`)).toBe(false);
  });
});

describe("withoutIds", () => {
  it("replaces generated ids, keeps their prefix, and leaves named ids and words", async () => {
    const { withoutIds } = await load();
    expect(withoutIds(`${ORIGIN}/console/users/user_01JDZ8K3Q7M2X9V4T6B1N5R8PW`)).toBe(
      `${ORIGIN}/console/users/user_*`,
    );
    expect(withoutIds("/api/v1/auth_attempts/att_0f9c2b6e-1d3a-4b5c-8e7f-0a1b2c3d4e5f")).toBe(
      "/api/v1/auth_attempts/att_*",
    );
    expect(withoutIds("session 0f9c2b6e-1d3a-4b5c-8e7f-0a1b2c3d4e5f expired")).toBe(
      "session * expired",
    );
    expect(withoutIds(`${ORIGIN}/api/v1/variables/SMTP_PASSWORD`)).toBe(
      `${ORIGIN}/api/v1/variables/*`,
    );
    expect(withoutIds("DELETE /api/v1/variables/stripe-key failed")).toBe(
      "DELETE /api/v1/variables/* failed",
    );
    expect(withoutIds("/console/projects/proj_platform/flow_definitions")).toBe(
      "/console/projects/proj_platform/flow_definitions",
    );
  });

  it("reaches view and resource URLs and error text", async () => {
    const { withoutQueries } = await load();
    const id = "user_01JDZ8K3Q7M2X9V4T6B1N5R8PW";
    const error = {
      type: "error",
      view: {
        url: `${ORIGIN}/console/users/${id}?tab=1`,
        referrer: `${ORIGIN}/console/users/${id}`,
      },
      error: {
        message: `GET /api/v1/users/${id} failed`,
        resource: { url: `${ORIGIN}/api/v1/users/${id}` },
      },
    } as unknown as RumEvent;

    withoutQueries(error);

    expect(error).toMatchObject({
      view: { url: `${ORIGIN}/console/users/user_*`, referrer: `${ORIGIN}/console/users/user_*` },
      error: {
        message: "GET /api/v1/users/user_* failed",
        resource: { url: `${ORIGIN}/api/v1/users/user_*` },
      },
    });
  });
});

describe("withoutQueries", () => {
  it("drops query strings and fragments from every URL an event carries", async () => {
    const { withoutQueries } = await load();
    const resource = {
      type: "resource",
      view: {
        url: `${ORIGIN}/console/invitations/accept?token=secret#t=1`,
        referrer: `${ORIGIN}/console/users?q=jane@example.com`,
      },
      resource: { url: `${ORIGIN}/api/v1/users?filter=email:jane@example.com` },
    } as unknown as RumEvent;
    const error = {
      type: "error",
      view: { url: `${ORIGIN}/console/users/u1` },
      error: { resource: { url: `${ORIGIN}/api/v1/users/u1?x=1` } },
    } as unknown as RumEvent;

    withoutQueries(resource);
    withoutQueries(error);

    expect(resource).toMatchObject({
      view: { url: `${ORIGIN}/console/invitations/accept`, referrer: `${ORIGIN}/console/users` },
      resource: { url: `${ORIGIN}/api/v1/users` },
    });
    expect(error).toMatchObject({
      view: { url: `${ORIGIN}/console/users/u1` },
      error: { resource: { url: `${ORIGIN}/api/v1/users/u1` } },
    });
  });

  it("drops the queries URLs in an error's message, stack and causes carry", async () => {
    const { withoutQueries } = await load();
    const error = {
      type: "error",
      view: { url: `${ORIGIN}/console/users` },
      error: {
        message: `GET ${ORIGIN}/api/v1/users?filter=email:jane@example.com failed: 500. Retry?`,
        stack: "Error: GET /api/v1/users?q=jane failed\n    at f (https://x.example/a.js?v=1:1:2)",
      },
    } as unknown as RumEvent;

    withoutQueries(error);

    expect(error).toMatchObject({
      error: {
        message: `GET ${ORIGIN}/api/v1/users failed: 500. Retry?`,
        stack: "Error: GET /api/v1/users failed\n    at f (https://x.example/a.js)",
      },
    });
  });

  it("drops a query whose value holds a parenthesis, and keeps a stack frame's", async () => {
    const { withoutQueriesIn } = await load();

    expect(withoutQueriesIn("GET /api/v1/users?q=(active)jane@example.com failed")).toBe(
      "GET /api/v1/users failed",
    );
    expect(withoutQueriesIn("at f (https://host/app.js?v=1:2:3)")).toBe(
      "at f (https://host/app.js)",
    );
    expect(withoutQueriesIn("GET /api/x?q=(a) at end")).toBe("GET /api/x at end");
  });

  it("drops every event of the invitation page's view", async () => {
    const { rumConfiguration } = await load();
    const beforeSend = rumConfiguration(SETTINGS, ORIGIN).beforeSend as (e: RumEvent) => boolean;
    const on = (url: string, type = "view") => ({ type, view: { url } }) as unknown as RumEvent;

    expect(beforeSend(on(`${ORIGIN}/console/invitations/accept`))).toBe(false);
    expect(beforeSend(on(`${ORIGIN}/console/invitations/accept#token=t`, "error"))).toBe(false);
    expect(beforeSend(on(`${ORIGIN}/console/invitations/accept/`, "resource"))).toBe(false);
    expect(beforeSend(on(`${ORIGIN}/console/invitations`))).toBe(true);
    expect(beforeSend(on(`${ORIGIN}/login?next=/console/invitations/accept`))).toBe(true);
  });

  it("drops an error whose causes quote a query, which the SDK would send unchanged", async () => {
    const { causesQuoteQueries, rumConfiguration } = await load();
    const quoting = {
      type: "error",
      view: { url: `${ORIGIN}/console` },
      error: { message: "failed", causes: [{ message: "fetch '/oauth/token?code=abc' failed" }] },
    } as unknown as RumEvent;
    const plain = {
      type: "error",
      view: { url: `${ORIGIN}/console` },
      error: { message: "failed", causes: [{ message: "fetch '/oauth/token' failed" }] },
    } as unknown as RumEvent;
    const beforeSend = rumConfiguration(SETTINGS, ORIGIN).beforeSend as (e: RumEvent) => boolean;

    expect(causesQuoteQueries(quoting)).toBe(true);
    expect(beforeSend(quoting)).toBe(false);
    expect(beforeSend(plain)).toBe(true);
  });

  it("reports a dropped error again, without its causes, its queries or its ids", async () => {
    const { rumConfiguration } = await load();
    const beforeSend = rumConfiguration(SETTINGS, ORIGIN).beforeSend as (e: RumEvent) => boolean;
    const chained = {
      type: "error",
      view: { url: `${ORIGIN}/console` },
      error: {
        message: "GET /api/v1/users/user_01JDZ8K3Q7M2X9V4T6B1N5R8PW?x=1 failed",
        stack: "Error: failed\n    at f (https://x.example/a.js?v=1:1:2)",
        causes: [{ message: "user_01JDZ8K3Q7M2X9V4T6B1N5R8PW not found" }],
      },
    } as unknown as RumEvent;

    expect(beforeSend(chained)).toBe(false);
    await Promise.resolve();

    expect(sdk.addError).toHaveBeenCalledOnce();
    const [again, context] = sdk.addError.mock.calls[0] as [Error, object];
    expect(again.message).toBe("GET /api/v1/users/user_* failed");
    expect(again.stack).toBe("Error: failed\n    at f (https://x.example/a.js)");
    expect(context).toEqual({ causes_dropped: true });
  });

  it("drops the queries of a long task's scripts", async () => {
    const { withoutQueries } = await load();
    const task = {
      type: "long_task",
      view: { url: `${ORIGIN}/console` },
      long_task: {
        scripts: [
          {
            source_url: `${ORIGIN}/console/assets/a.js?v=1`,
            invoker: "https://x.example/b.js?t=2",
          },
          {},
        ],
      },
    } as unknown as RumEvent;

    withoutQueries(task);

    expect(task).toMatchObject({
      long_task: {
        scripts: [
          { source_url: `${ORIGIN}/console/assets/a.js`, invoker: "https://x.example/b.js" },
          {},
        ],
      },
    });
  });
});
