import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { signedInUserId } from "@/auth/session";
import { _setRuntimeForTesting } from "@/runtime/runtime";

import { DEVICE_ID_STORAGE_KEY } from "./mixpanel";
import { analyticsHeader, sendEvent } from "./send";

vi.mock("@/auth/session", () => ({ signedInUserId: vi.fn() }));

const released = {
  analytics: { server_kind: "self_hosted", server_version: "1.2.3", environment: "production" },
  mode: "production",
  production: true,
  automated: false,
} as const;

/** Console ADR 0008: who sends analytics, and as which environment. */
describe("analyticsHeader", () => {
  it("is absent when the server's document carries no analytics", () => {
    expect(analyticsHeader({ ...released, analytics: undefined })).toBeUndefined();
  });

  it("is absent under a test runner or a scripted browser", () => {
    expect(analyticsHeader({ ...released, mode: "test" })).toBeUndefined();
    expect(analyticsHeader({ ...released, automated: true })).toBeUndefined();
  });

  it("names the surface, the server and production for a released build", () => {
    expect(analyticsHeader(released)).toEqual({
      surface: "console",
      console_version: "1.2.3",
      server_kind: "self_hosted",
      environment: "production",
    });
    expect(analyticsHeader({ ...released, production: false })?.environment).toBe("development");
  });

  it("keeps a deployment the server calls development out of production", () => {
    // A preview deployment of the cloud reports a commit like production does.
    const analytics = {
      server_kind: "cloud",
      server_version: "76055f332a66a4bbc19f4705eb74703cb7803859",
      environment: "development",
    } as const;

    expect(analyticsHeader({ ...released, analytics })?.environment).toBe("development");
  });
});

describe("sendEvent", () => {
  const fetchMock = vi.fn<typeof fetch>(async () => new Response());

  beforeEach(() => {
    fetchMock.mockClear();
    vi.stubGlobal("fetch", fetchMock);
    // Under Vitest's own mode no page sends anything.
    vi.stubEnv("MODE", "development");
    localStorage.clear();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.unstubAllEnvs();
  });

  it("leaves the browser untouched while the server has analytics off", () => {
    _setRuntimeForTesting({ mode: "standalone" });

    sendEvent("viewed_page", { page: "/users" });

    expect(fetchMock).not.toHaveBeenCalled();
    expect(localStorage.getItem(DEVICE_ID_STORAGE_KEY)).toBeNull();
  });

  it("sends the event with the header, keyed by a hash of who is signed in", async () => {
    _setRuntimeForTesting({
      mode: "standalone",
      analytics: { server_kind: "local", server_version: "1.2.3", environment: "development" },
    });
    vi.mocked(signedInUserId).mockReturnValue("usr_1");

    sendEvent("viewed_page", { page: "/users", view: "list" });
    await vi.waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));

    const body = fetchMock.mock.calls[0]?.[1]?.body as URLSearchParams;
    const { event, properties } = JSON.parse(body.get("data") ?? "")[0];
    expect(event).toBe("viewed_page");
    expect(properties).toMatchObject({
      surface: "console",
      console_version: "1.2.3",
      server_kind: "local",
      environment: "development",
      page: "/users",
      view: "list",
    });
    expect(properties.$user_id).toMatch(/^[0-9a-f]{64}$/);
  });
});
