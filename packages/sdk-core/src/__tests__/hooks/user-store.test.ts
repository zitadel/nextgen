import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { serveMockFlowApi } from "@zitadel/api-mock/vitest-browser";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { _resetSessionStoresForTesting, sessionStore } from "../../hooks/session-store.js";
import { userStore } from "../../hooks/user-store.js";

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

  it("returns another store for options that differ as passed", () => {
    configureZitadel({ projectId: "proj-1" });

    expect(userStore()).not.toBe(userStore({ projectId: "proj-1" }));
  });

  it("reads the project configured after the store was created", async () => {
    applySession(BOB);
    const store = userStore();
    configureZitadel({ projectId: "proj-1" });

    await expect(store.settled()).resolves.toMatchObject({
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

  it("shares the session read with the session store", async () => {
    applySession(BOB);
    configureZitadel({ projectId: "proj-1" });
    const user = userStore();
    user.subscribe(() => {});
    await user.settled();

    expect(sessionStore().getSnapshot().status).toBe("authenticated");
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
