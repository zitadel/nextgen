import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { serveMockFlowApi } from "@zitadel/api-mock/vitest-browser";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { _resetSessionStoresForTesting, sessionStore } from "../../session.js";

// What a single read maps a response to is tested in session.spec.ts; these
// cases cover sharing, ordering, lifetime and the snapshot contract.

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
  vi.useRealTimers();
  _resetConfigForTesting();
});

describe("sessionStore()", () => {
  it("reads nothing until something subscribes, then publishes the answer", async () => {
    applySession(BOB);
    const store = sessionStore({ projectId: "proj-1" });

    expect(store.getSnapshot().status).toBe("loading");

    const heard: string[] = [];
    store.subscribe(() => heard.push(store.getSnapshot().status));
    await store.settled();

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
    expect(heard).toContain("authenticated");
  });

  it("returns one handle for the same options and another for different options", () => {
    configureZitadel({ projectId: "proj-1" });

    const bare = sessionStore();
    const explicit = sessionStore({ projectId: "proj-1" });

    expect(sessionStore()).toBe(bare);
    expect(sessionStore({ projectId: "proj-1" })).toBe(explicit);
    expect(bare).not.toBe(explicit);
  });

  it("reads the project configured after the handle was created", async () => {
    applySession(BOB);
    const store = sessionStore();
    configureZitadel({ projectId: "proj-1" });

    await expect(store.settled()).resolves.toMatchObject({
      status: "authenticated",
      session: { userId: "user-1" },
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
});
