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
    // The SHA-256 of `usr_1` as lowercase hex, as the CLI computes it.
    expect(properties.$user_id).toBe(
      "ac9852aff2e92a734c6c3f72ac9270f1d0661639b6080ee5e964182d0181a7a1",
    );
    expect(JSON.stringify(properties)).not.toContain("usr_1");
  });

  it("still sends, naming nobody, where the browser cannot hash", async () => {
    _setRuntimeForTesting({
      mode: "standalone",
      analytics: { server_kind: "local", environment: "development" },
    });
    vi.mocked(signedInUserId).mockReturnValue("usr_2");
    const { randomUUID } = crypto;
    vi.stubGlobal("crypto", { randomUUID: randomUUID.bind(crypto) });

    sendEvent("viewed_page", { page: "/users" });
    await vi.waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));

    const body = fetchMock.mock.calls[0]?.[1]?.body as URLSearchParams;
    expect(JSON.parse(body.get("data") ?? "")[0].properties).not.toHaveProperty("$user_id");
  });
});
