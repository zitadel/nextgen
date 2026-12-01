import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { serveMockFlowApi } from "@zitadel/api-mock/vitest-browser";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { _resetSessionStoresForTesting, sessionStore } from "../../session.js";

const mock = serveMockFlowApi();

const BOB = {
  project_id: "proj-1",
  user_id: "user-1",
  user: { user_id: "user-1", display: "Bob" },
};

beforeEach(() => {
  _resetConfigForTesting();
  _resetSessionStoresForTesting();
});

afterEach(() => {
  _resetSessionStoresForTesting();
  vi.useRealTimers();
  _resetConfigForTesting();
});

describe("sessionStore()", () => {
  it("is loading before a subscriber comes, and publishes the answer the subscriber starts", async () => {
    applySession(BOB);
    const store = sessionStore({ projectId: "proj-1" });
    const before = store.getSnapshot();

    store.subscribe(() => {});

    expect(before.status).toBe("loading");
    await vi.waitFor(() => {
      expect(store.getSnapshot()).toEqual({
        status: "authenticated",
        session: {
          userId: "user-1",
          identifier: null,
          identifierProperty: null,
          display: "Bob",
        },
        error: null,
        isRefreshing: false,
      });
    });
  });

  it("returns one handle for options that resolve to the same project", () => {
    configureZitadel({ projectId: "proj-1" });

    expect(sessionStore()).toBe(sessionStore({ projectId: "proj-1" }));
  });

  it("shares one handle between {} and { projectId } once configureZitadel has run", () => {
    sessionStore({});
    configureZitadel({ projectId: "proj-1" });

    expect(sessionStore({})).toBe(sessionStore({ projectId: "proj-1" }));
  });

  it("returns another handle for options that resolve to another project", () => {
    configureZitadel({ projectId: "proj-1" });

    expect(sessionStore({ projectId: "proj-2" })).not.toBe(sessionStore());
  });

  it("reads again for a subscriber that comes after a no_project answer", async () => {
    applySession(BOB);
    const store = sessionStore();
    store.subscribe(() => {});
    await store.settled();
    configureZitadel({ projectId: "proj-1" });

    store.subscribe(() => {});

    await vi.waitFor(() => {
      expect(store.getSnapshot()).toMatchObject({
        status: "authenticated",
        session: { userId: "user-1" },
        error: null,
      });
    });
  });

  it("settled() reads again for a no_project answer once configureZitadel has run", async () => {
    applySession(BOB);
    const store = sessionStore();
    store.subscribe(() => {});
    await vi.waitFor(() => {
      expect(store.getSnapshot().status).toBe("error");
    });
    configureZitadel({ projectId: "proj-1" });

    await expect(store.settled()).resolves.toMatchObject({ status: "authenticated" });
  });

  it("reads the project configured after the handle was created on refresh", async () => {
    applySession({ ...BOB, project_id: "proj-2" });
    const store = sessionStore();
    configureZitadel({ projectId: "proj-1" });
    await expect(store.settled()).resolves.toMatchObject({ status: "unauthenticated" });

    _resetConfigForTesting();
    configureZitadel({ projectId: "proj-2" });

    await expect(store.refresh()).resolves.toMatchObject({
      status: "authenticated",
      session: { userId: "user-1" },
    });
  });

  it("keeps a mounted handle's answer when configureZitadel changes the project", async () => {
    applySession({ ...BOB, project_id: "proj-2" });
    configureZitadel({ projectId: "proj-1" });
    const store = sessionStore();
    store.subscribe(() => {});
    await store.settled();

    _resetConfigForTesting();
    configureZitadel({ projectId: "proj-2" });
    await new Promise((resolve) => {
      setTimeout(resolve, 50);
    });

    expect(store.getSnapshot().status).toBe("unauthenticated");
  });

  it("reads the newly configured project on the next refresh of a mounted handle", async () => {
    applySession({ ...BOB, project_id: "proj-2" });
    configureZitadel({ projectId: "proj-1" });
    const store = sessionStore();
    store.subscribe(() => {});
    await store.settled();

    _resetConfigForTesting();
    configureZitadel({ projectId: "proj-2" });

    await expect(store.refresh()).resolves.toMatchObject({ status: "authenticated" });
  });

  it("reports options it cannot read as error session.read_failed, not a rejection", async () => {
    const store = sessionStore({ projectId: "proj-1", proxyPath: 42 as unknown as string });

    await expect(store.settled()).resolves.toMatchObject({
      status: "error",
      session: null,
      error: { code: "session.read_failed" },
    });
  });

  it("reports a missing project as error session.no_project, not signed out", async () => {
    const store = sessionStore();

    await expect(store.settled()).resolves.toMatchObject({
      status: "error",
      error: { code: "session.no_project" },
    });
  });

  it("reports a failed first read as error session.read_failed", async () => {
    mock.current.failNextSessionRead();

    const snapshot = await sessionStore({ projectId: "proj-1" }).settled();

    expect(snapshot).toMatchObject({ status: "error", session: null });
    expect(snapshot.error).toEqual({
      code: "session.read_failed",
      message: expect.stringContaining("HTTP 503"),
    });
  });

  it("freezes the error of a failed read, so a component cannot change it", async () => {
    mock.current.failNextSessionRead();

    const snapshot = await sessionStore({ projectId: "proj-1" }).settled();

    expect(Object.isFrozen(snapshot.error)).toBe(true);
  });

  it("refresh() resolves with the new snapshot and flags isRefreshing while it runs", async () => {
    applySession(BOB);
    const store = sessionStore({ projectId: "proj-1" });
    store.subscribe(() => {});
    await store.settled();

    applySession(null);
    const refreshing = store.refresh();
    expect(store.getSnapshot()).toMatchObject({ status: "authenticated", isRefreshing: true });

    await expect(refreshing).resolves.toEqual({
      status: "unauthenticated",
      session: null,
      error: null,
      isRefreshing: false,
    });
  });

  it("keeps the last answer when a refresh fails, and reports the failure beside it", async () => {
    applySession(BOB);
    const store = sessionStore({ projectId: "proj-1" });
    store.subscribe(() => {});
    await store.settled();

    mock.current.failNextSessionRead();
    const snapshot = await store.refresh();

    expect(snapshot).toMatchObject({
      status: "authenticated",
      session: { userId: "user-1" },
      error: { code: "session.read_failed" },
      isRefreshing: false,
    });
  });

  it("keeps the other listeners and the refresh going when one listener throws", async () => {
    applySession(BOB);
    const store = sessionStore({ projectId: "proj-1" });
    const reached: string[] = [];
    store.subscribe(() => {
      reached.push("thrower");
      throw new Error("listener failed");
    });
    store.subscribe(() => reached.push("other"));
    await store.settled();

    applySession(null);
    await expect(store.refresh()).resolves.toMatchObject({ status: "unauthenticated" });
    expect(reached).toContain("other");
  });

  it("settled() waits for the first answer without a subscriber", async () => {
    applySession(BOB);

    await expect(sessionStore({ projectId: "proj-1" }).settled()).resolves.toMatchObject({
      status: "authenticated",
    });
  });

  it("forgets the read 1000 ms after the last subscriber leaves, so a later one reads again", async () => {
    applySession(BOB);
    const store = sessionStore({ projectId: "proj-1" });
    const unsubscribe = store.subscribe(() => {});
    await store.settled();
    vi.useFakeTimers();
    unsubscribe();
    await vi.advanceTimersByTimeAsync(1000);
    vi.useRealTimers();

    expect(store.getSnapshot().status).toBe("loading");
    applySession(null);
    store.subscribe(() => {});
    await store.settled();

    expect(store.getSnapshot().status).toBe("unauthenticated");
  });

  it("re-reads a mounted store when the page announces a sign-out", async () => {
    applySession(BOB);
    const store = sessionStore({ projectId: "proj-1" });
    store.subscribe(() => {});
    await vi.waitFor(() => {
      expect(store.getSnapshot().status).toBe("authenticated");
    });

    applySession(null);
    document.dispatchEvent(new CustomEvent("zitadel-signout", { bubbles: true, composed: true }));

    await vi.waitFor(() => {
      expect(store.getSnapshot().status).toBe("unauthenticated");
    });
  });
});
