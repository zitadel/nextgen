import { readFile } from "node:fs/promises";
import { join } from "node:path";

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { parse } from "yaml";

import { signedInUserId } from "@/auth/session";
import { _setRuntimeForTesting } from "@/runtime/runtime";

import { DEVICE_ID_STORAGE_KEY } from "./mixpanel";
import { analyticsHeader, sendEvent } from "./send";

vi.mock("@/auth/session", () => ({ signedInUserId: vi.fn() }));

/**
 * `docs/product-analytics-events.yaml` is the contract for what the console
 * may send to Mixpanel: a name in a saved report cannot be renamed later.
 */
const catalogPath = join(import.meta.dirname, "../../../../docs/product-analytics-events.yaml");

/** What Mixpanel's track API takes beside an event's properties. */
const TRANSPORT = ["token", "time"];

/**
 * How the catalog's `user_hash` reaches Mixpanel: in its identity fields
 * beside the browser's id, not under its own name, as from the CLI (ADR 096).
 */
const IDENTITY = ["$user_id", "$device_id"];

const released = {
  analytics: { server_kind: "self_hosted", environment: "production" },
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
      server_kind: "self_hosted",
      environment: "production",
    });
    expect(analyticsHeader({ ...released, production: false })?.environment).toBe("development");
  });

  it("keeps a deployment the server calls development out of production", () => {
    // A preview deployment of the cloud is a production build like any other.
    const analytics = { server_kind: "cloud", environment: "development" } as const;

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
      analytics: { server_kind: "local", environment: "development" },
    });
    vi.mocked(signedInUserId).mockReturnValue("usr_1");

    sendEvent("viewed_page", { page: "/users", view: "list" });
    await vi.waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));

    const body = fetchMock.mock.calls[0]?.[1]?.body as URLSearchParams;
    const { event, properties } = JSON.parse(body.get("data") ?? "")[0];
    expect(event).toBe("viewed_page");
    expect(properties).toMatchObject({
      surface: "console",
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
    // A page not served securely: random values, but no `subtle`.
    vi.stubGlobal("crypto", { getRandomValues: crypto.getRandomValues.bind(crypto) });

    sendEvent("viewed_page", { page: "/users" });
    await vi.waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));

    const body = fetchMock.mock.calls[0]?.[1]?.body as URLSearchParams;
    expect(JSON.parse(body.get("data") ?? "")[0].properties).not.toHaveProperty("$user_id");
  });

  it.each([
    ["viewed_page", { page: "/users", view: "list", tab: "active" }],
    ["selected_project", { page: "/projects" }],
    ["completed_action", { operation: "createUser", page: "/users", view: "list" }],
  ])(
    "sends %s with the header and exactly the properties the catalog lists",
    async (event, properties) => {
      const catalog = parse(await readFile(catalogPath, "utf8"));
      const listed = catalog.components.console.events[event];
      _setRuntimeForTesting({
        mode: "standalone",
        analytics: { server_kind: "self_hosted", environment: "production" },
      });
      vi.mocked(signedInUserId).mockReturnValue("usr_1");

      sendEvent(event, properties);
      await vi.waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));

      const body = fetchMock.mock.calls[0]?.[1]?.body as URLSearchParams;
      const sent = JSON.parse(body.get("data") ?? "")[0].properties;
      // The console does not learn the server's version, so it sends none.
      const header = (catalog.header.properties as string[]).filter(
        (name) => name !== "<surface>_version",
      );

      expect(listed.status).toBe("emitted");
      expect(listed.destinations).toEqual(["mixpanel"]);
      expect(listed.properties).toContain("user_hash");
      expect(Object.keys(sent).sort()).toEqual(
        [
          ...TRANSPORT,
          ...header,
          ...(listed.properties as string[]).flatMap((name) =>
            name === "user_hash" ? IDENTITY : [name],
          ),
        ].sort(),
      );
    },
  );
});
