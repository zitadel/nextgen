import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { _setRuntimeForTesting } from "@/runtime/runtime";

import { DEVICE_ID_STORAGE_KEY, postToMixpanel } from "./mixpanel";
import {
  type AnalyticsEnvironment,
  type AnalyticsTarget,
  resolveAnalyticsTarget,
  sendEvent,
} from "./send";

vi.mock("./mixpanel", async (original) => ({
  ...(await original<typeof import("./mixpanel")>()),
  postToMixpanel: vi.fn(),
}));

const released: AnalyticsEnvironment = {
  analytics: { server_kind: "self_hosted", server_version: "1.2.3", environment: "production" },
  mode: "production",
  production: true,
  automated: false,
};

/** Console ADR 0008: who sends analytics, and as which environment. */
describe("resolveAnalyticsTarget", () => {
  it("sends nothing when the server's document carries no analytics", () => {
    expect(resolveAnalyticsTarget({ ...released, analytics: undefined })).toBeUndefined();
  });

  it("sends nothing under a test runner or a scripted browser", () => {
    expect(resolveAnalyticsTarget({ ...released, mode: "test" })).toBeUndefined();
    expect(resolveAnalyticsTarget({ ...released, automated: true })).toBeUndefined();
  });

  it("gives a released build the header and the production environment", () => {
    expect(resolveAnalyticsTarget(released)).toEqual({
      environment: "production",
      header: { surface: "console", console_version: "1.2.3", server_kind: "self_hosted" },
    });
    expect(resolveAnalyticsTarget({ ...released, production: false })?.environment).toBe(
      "development",
    );
  });

  it("keeps a deployment the server calls development out of production", () => {
    // A preview deployment of the cloud reports a commit like production does.
    const analytics = {
      server_kind: "cloud",
      server_version: "76055f332a66a4bbc19f4705eb74703cb7803859",
      environment: "development",
    } as const;

    expect(resolveAnalyticsTarget({ ...released, analytics })?.environment).toBe("development");
  });
});

describe("sendEvent", () => {
  const target: AnalyticsTarget = {
    environment: "development",
    header: { surface: "console", console_version: "1.2.3", server_kind: "local" },
  };

  beforeEach(() => {
    vi.mocked(postToMixpanel).mockClear();
    localStorage.clear();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("leaves the browser untouched when the page sends no analytics", () => {
    const fetchMock = vi.fn<typeof fetch>(async () => new Response());
    vi.stubGlobal("fetch", fetchMock);
    // What a spec's page resolves to on its own, even with analytics on:
    _setRuntimeForTesting({
      mode: "standalone",
      analytics: { server_kind: "local", environment: "development" },
    });

    sendEvent("viewed_page", { page: "/users" });
    sendEvent("viewed_page", { page: "/users" }, undefined);

    expect(postToMixpanel).not.toHaveBeenCalled();
    expect(fetchMock).not.toHaveBeenCalled();
    expect(localStorage.getItem(DEVICE_ID_STORAGE_KEY)).toBeNull();
  });

  it("hands the event on with the header, its environment and who is signed in", () => {
    sendEvent("viewed_page", { page: "/users", view: "list" }, target, "usr_1");

    expect(postToMixpanel).toHaveBeenCalledExactlyOnceWith(
      "development",
      "viewed_page",
      {
        surface: "console",
        console_version: "1.2.3",
        server_kind: "local",
        environment: "development",
        page: "/users",
        view: "list",
      },
      "usr_1",
    );
  });

  it("names nobody while no session has been read", () => {
    sendEvent("viewed_page", { page: "/login" }, target);

    expect(vi.mocked(postToMixpanel).mock.calls[0]?.[3]).toBeUndefined();
  });
});
