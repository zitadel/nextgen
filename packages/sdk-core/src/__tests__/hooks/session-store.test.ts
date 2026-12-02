import { applySession } from "@zitadel/api-mock";
import { serveMockFlowApi } from "@zitadel/api-mock/vitest-browser";
import { afterEach, describe, expect, it, vi } from "vitest";

import { sessionStore } from "../../session.js";

const mock = serveMockFlowApi();

afterEach(() => {
  vi.useRealTimers();
});

describe("sessionStore()", () => {
  it("is loading before a subscriber comes, and publishes the answer the subscriber starts", async () => {
    applySession({
      project_id: "proj-loading",
      user_id: "user-1",
      user: { user_id: "user-1", display: "Bob" },
    });
    const store = sessionStore({ projectId: "proj-loading" });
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
    expect(sessionStore({ projectId: "proj-1" })).toBe(sessionStore({ projectId: "proj-1" }));
  });

  it("returns another handle for options that resolve to another project", () => {
    expect(sessionStore({ projectId: "proj-other-a" })).not.toBe(
      sessionStore({ projectId: "proj-other-b" }),
    );
  });

  it("reports options it cannot read as error session.read_failed, not a rejection", async () => {
    const store = sessionStore({ projectId: "proj-bad-proxy", proxyPath: 42 as unknown as string });

    await expect(store.settled()).resolves.toMatchObject({
      status: "error",
      session: null,
      error: { code: "session.read_failed" },
    });
  });

  it("reports a missing project as error session.no_project, not signed out", async () => {
    const store = sessionStore({ projectId: "" });

    await expect(store.settled()).resolves.toMatchObject({
      status: "error",
      error: { code: "session.no_project" },
    });
  });

  it("reports a failed first read as error session.read_failed", async () => {
    mock.current.failNextSessionRead();

    const snapshot = await sessionStore({ projectId: "proj-failed-read" }).settled();

    expect(snapshot).toMatchObject({ status: "error", session: null });
    expect(snapshot.error).toEqual({
      code: "session.read_failed",
      message: expect.stringContaining("HTTP 503"),
    });
  });

  it("freezes the error of a failed read, so a component cannot change it", async () => {
    mock.current.failNextSessionRead();

    const snapshot = await sessionStore({ projectId: "proj-frozen-error" }).settled();

    expect(Object.isFrozen(snapshot.error)).toBe(true);
  });

  it("refresh() resolves with the new snapshot and flags isRefreshing while it runs", async () => {
    applySession({
      project_id: "proj-refresh",
      user_id: "user-1",
      user: { user_id: "user-1", display: "Bob" },
    });
    const store = sessionStore({ projectId: "proj-refresh" });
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
    applySession({
      project_id: "proj-keep-answer",
      user_id: "user-1",
      user: { user_id: "user-1", display: "Bob" },
    });
    const store = sessionStore({ projectId: "proj-keep-answer" });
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
    applySession({
      project_id: "proj-listeners",
      user_id: "user-1",
      user: { user_id: "user-1", display: "Bob" },
    });
    const store = sessionStore({ projectId: "proj-listeners" });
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
    applySession({
      project_id: "proj-settled",
      user_id: "user-1",
      user: { user_id: "user-1", display: "Bob" },
    });

    await expect(sessionStore({ projectId: "proj-settled" }).settled()).resolves.toMatchObject({
      status: "authenticated",
    });
  });

  it("forgets the read 1000 ms after the last subscriber leaves, so a later one reads again", async () => {
    applySession({
      project_id: "proj-forget",
      user_id: "user-1",
      user: { user_id: "user-1", display: "Bob" },
    });
    const store = sessionStore({ projectId: "proj-forget" });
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
    applySession({
      project_id: "proj-signout",
      user_id: "user-1",
      user: { user_id: "user-1", display: "Bob" },
    });
    const store = sessionStore({ projectId: "proj-signout" });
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
