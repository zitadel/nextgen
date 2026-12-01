import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { _resetSessionStoresForTesting } from "../../hooks/session-store.js";
import { userStore } from "../../hooks/user-store.js";

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "content-type": "application/json" },
  });
}

const signedIn = () =>
  jsonResponse({
    project_id: "proj-1",
    user_id: "user-1",
    user: { display: "Bob" },
  });

const fetchMock = vi.fn<typeof fetch>();
const flush = () => new Promise((resolve) => setTimeout(resolve, 0));

beforeEach(() => {
  _resetConfigForTesting();
  _resetSessionStoresForTesting();
  fetchMock.mockReset();
  vi.stubGlobal("fetch", fetchMock);
  vi.stubGlobal("window", {});
});

afterEach(() => {
  vi.unstubAllGlobals();
  _resetConfigForTesting();
});

describe("userStore()", () => {
  it("publishes the signed-in user as the user, with the session's status", async () => {
    fetchMock.mockResolvedValue(signedIn());
    const store = userStore({ projectId: "proj-1" });
    store.subscribe(() => {});
    await flush();

    expect(store.getSnapshot()).toEqual({
      status: "authenticated",
      user: { userId: "user-1", identifier: null, identifierProperty: null, display: "Bob" },
      error: null,
      isRefreshing: false,
    });
  });

  it("returns the same store for the same project", () => {
    expect(userStore({ projectId: "proj-1" })).toBe(userStore({ projectId: "proj-1" }));
  });

  it("returns the same object for an unchanged answer", async () => {
    fetchMock.mockResolvedValue(signedIn());
    const store = userStore({ projectId: "proj-1" });
    store.subscribe(() => {});
    await flush();

    expect(store.getSnapshot()).toBe(store.getSnapshot());
  });

  it("shares the session read with the session store", async () => {
    fetchMock.mockResolvedValue(signedIn());
    configureZitadel({ projectId: "proj-1" });
    const user = userStore();
    user.subscribe(() => {});
    await flush();

    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("resolves refresh() with the user view of the newest read", async () => {
    fetchMock.mockResolvedValue(
      jsonResponse({ code: "auth.unauthorized", message: "No session" }, 401),
    );
    const store = userStore({ projectId: "proj-1" });
    store.subscribe(() => {});
    await flush();

    await expect(store.refresh()).resolves.toMatchObject({ status: "unauthenticated", user: null });
  });

  it("serves the loading view on the server", () => {
    vi.stubGlobal("window", undefined);
    const store = userStore({ projectId: "proj-1" });

    expect(store.getServerSnapshot()).toMatchObject({ status: "loading", user: null });
    expect(fetchMock).not.toHaveBeenCalled();
  });
});

describe("userStore() snapshots", () => {
  it("are frozen, and their user cannot be changed", async () => {
    fetchMock.mockResolvedValue(signedIn());
    const store = userStore({ projectId: "proj-1" });
    store.subscribe(() => {});
    await flush();
    const snapshot = store.getSnapshot();

    expect(Object.isFrozen(snapshot)).toBe(true);
    expect(Object.isFrozen(snapshot.user)).toBe(true);
    expect(() => {
      (snapshot as { status: string }).status = "error";
    }).toThrow(TypeError);
  });
});
