import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { serveMockFlowApi } from "@zitadel/api-mock/vitest-browser";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { _resetSessionStoresForTesting, sessionStore, userStore } from "../../session.js";

serveMockFlowApi();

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

describe("userStore()", () => {
  it("publishes the signed-in user as the user, with the session's status", async () => {
    applySession(BOB);
    const store = userStore({ projectId: "proj-1" });
    store.subscribe(() => {});
    await store.settled();

    expect(store.getSnapshot()).toEqual({
      status: "authenticated",
      user: { userId: "user-1", identifier: null, identifierProperty: null, display: "Bob" },
      error: null,
      isRefreshing: false,
    });
  });

  it("returns the same store for the same options", () => {
    expect(userStore({ projectId: "proj-1" })).toBe(userStore({ projectId: "proj-1" }));
  });

  it("returns one store for options that resolve to the same project", () => {
    configureZitadel({ projectId: "proj-1" });

    expect(userStore()).toBe(userStore({ projectId: "proj-1" }));
  });

  it("shares one store between {} and { projectId } once configureZitadel has run", () => {
    userStore({});
    configureZitadel({ projectId: "proj-1" });

    expect(userStore({})).toBe(userStore({ projectId: "proj-1" }));
  });

  it("returns the authenticated view of an answered session store before any subscribe", async () => {
    applySession(BOB);
    const session = sessionStore({ projectId: "proj-1" });
    session.subscribe(() => {});
    await session.settled();

    expect(userStore({ projectId: "proj-1" }).getSnapshot()).toMatchObject({
      status: "authenticated",
      user: { userId: "user-1" },
    });
  });

  it("reads again for a subscriber that comes after a no_project answer", async () => {
    applySession(BOB);
    const store = userStore();
    store.subscribe(() => {});
    await store.settled();
    configureZitadel({ projectId: "proj-1" });

    store.subscribe(() => {});

    await vi.waitFor(() => {
      expect(store.getSnapshot()).toMatchObject({ status: "authenticated", error: null });
    });
  });

  it("reads the project configured after the store was created on refresh", async () => {
    applySession({ ...BOB, project_id: "proj-2" });
    const store = userStore();
    configureZitadel({ projectId: "proj-1" });
    await expect(store.settled()).resolves.toMatchObject({ status: "unauthenticated" });

    _resetConfigForTesting();
    configureZitadel({ projectId: "proj-2" });

    await expect(store.refresh()).resolves.toMatchObject({
      status: "authenticated",
      user: { userId: "user-1" },
    });
  });

  it("returns the same object for an unchanged answer", async () => {
    applySession(BOB);
    const store = userStore({ projectId: "proj-1" });
    store.subscribe(() => {});
    await store.settled();

    expect(store.getSnapshot()).toBe(store.getSnapshot());
  });

  it("starts with the session's answer and no loading phase, without a read of its own", async () => {
    applySession(BOB);
    const session = sessionStore({ projectId: "proj-1" });
    session.subscribe(() => {});
    await session.settled();
    applySession(null);
    const user = userStore({ projectId: "proj-1" });
    const heard: string[] = [];

    user.subscribe(() => heard.push(user.getSnapshot().status));
    await user.settled();

    expect({ now: user.getSnapshot().status, heard }).toEqual({
      now: "authenticated",
      heard: ["authenticated"],
    });
  });

  it("follows a refresh of the session store", async () => {
    applySession(BOB);
    const user = userStore({ projectId: "proj-1" });
    user.subscribe(() => {});
    await user.settled();

    applySession(null);
    await sessionStore({ projectId: "proj-1" }).refresh();

    expect(user.getSnapshot()).toMatchObject({ status: "unauthenticated", user: null });
  });

  it("forgets its answer once the session store it follows forgets it too", async () => {
    applySession(BOB);
    const user = userStore({ projectId: "proj-1" });
    const unsubscribe = user.subscribe(() => {});
    await user.settled();
    vi.useFakeTimers();

    unsubscribe();
    await vi.advanceTimersByTimeAsync(2000);

    expect(user.getSnapshot().status).toBe("loading");
  });

  it("returns a new store once its answer and its session store's are forgotten", async () => {
    applySession(BOB);
    const user = userStore({ projectId: "proj-1" });
    const unsubscribe = user.subscribe(() => {});
    await user.settled();
    vi.useFakeTimers();

    unsubscribe();
    await vi.advanceTimersByTimeAsync(2000);

    expect(userStore({ projectId: "proj-1" })).not.toBe(user);
  });

  it("follows the session store that a sign-out reads after the earlier one was forgotten", async () => {
    applySession(BOB);
    const session = sessionStore({ projectId: "proj-1" });
    const unsubscribe = session.subscribe(() => {});
    await session.settled();
    const user = userStore({ projectId: "proj-1" });
    const rendered = user.getSnapshot().status;
    vi.useFakeTimers();
    unsubscribe();
    await vi.advanceTimersByTimeAsync(1000);
    vi.useRealTimers();
    user.subscribe(() => {});
    await user.settled();
    applySession(null);

    document.dispatchEvent(new CustomEvent("zitadel-signout"));

    await vi.waitFor(() => {
      expect({ rendered, now: user.getSnapshot().status }).toEqual({
        rendered: "authenticated",
        now: "unauthenticated",
      });
    });
  });

  it("resolves refresh() with the user view of the newest read", async () => {
    applySession(BOB);
    const store = userStore({ projectId: "proj-1" });
    store.subscribe(() => {});
    await store.settled();

    applySession(null);

    await expect(store.refresh()).resolves.toMatchObject({ status: "unauthenticated", user: null });
  });
});

describe("userStore() snapshots", () => {
  it("are frozen, and their user cannot be changed", async () => {
    applySession(BOB);
    const store = userStore({ projectId: "proj-1" });
    store.subscribe(() => {});
    await store.settled();
    const snapshot = store.getSnapshot();

    expect(Object.isFrozen(snapshot)).toBe(true);
    expect(Object.isFrozen(snapshot.user)).toBe(true);
    expect(() => {
      (snapshot as { status: string }).status = "error";
    }).toThrow(TypeError);
  });
});
