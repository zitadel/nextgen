import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { afterEach, describe, expect, vi } from "vitest";

import { configureZitadel } from "../../config.js";
import { sessionStore, userStore } from "../../session.js";

afterEach(() => {
  vi.useRealTimers();
});

describe("userStore()", () => {
  it("publishes the signed-in user as the user, with the session's status", async () => {
    applySession({
      project_id: "us0",
      user_id: "user-1",
      user: { user_id: "user-1", display: "Bob" },
    });
    const store = userStore({ projectId: "us0" });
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
    expect(userStore({ projectId: "us1" })).toBe(userStore({ projectId: "us1" }));
  });

  it("returns the authenticated view of an answered session store before any subscribe", async () => {
    applySession({
      project_id: "us2",
      user_id: "user-1",
      user: { user_id: "user-1", display: "Bob" },
    });
    const session = sessionStore({ projectId: "us2" });
    session.subscribe(() => {});
    await session.settled();

    expect(userStore({ projectId: "us2" }).getSnapshot()).toMatchObject({
      status: "authenticated",
      user: { userId: "user-1" },
    });
  });

  it("returns the same object for an unchanged answer", async () => {
    applySession({
      project_id: "us3",
      user_id: "user-1",
      user: { user_id: "user-1", display: "Bob" },
    });
    const store = userStore({ projectId: "us3" });
    store.subscribe(() => {});
    await store.settled();

    expect(store.getSnapshot()).toBe(store.getSnapshot());
  });

  it("starts with the session's answer and no loading phase, without a read of its own", async () => {
    applySession({
      project_id: "us4",
      user_id: "user-1",
      user: { user_id: "user-1", display: "Bob" },
    });
    const session = sessionStore({ projectId: "us4" });
    session.subscribe(() => {});
    await session.settled();
    applySession(null);
    const user = userStore({ projectId: "us4" });
    const heard: string[] = [];

    user.subscribe(() => heard.push(user.getSnapshot().status));
    await user.settled();

    expect({ now: user.getSnapshot().status, heard }).toEqual({
      now: "authenticated",
      heard: ["authenticated"],
    });
  });

  it("follows a refresh of the session store", async () => {
    applySession({
      project_id: "us5",
      user_id: "user-1",
      user: { user_id: "user-1", display: "Bob" },
    });
    const user = userStore({ projectId: "us5" });
    user.subscribe(() => {});
    await user.settled();

    applySession(null);
    await sessionStore({ projectId: "us5" }).refresh();

    expect(user.getSnapshot()).toMatchObject({ status: "unauthenticated", user: null });
  });

  it("forgets its answer once the session store it follows forgets it too", async () => {
    applySession({
      project_id: "us6",
      user_id: "user-1",
      user: { user_id: "user-1", display: "Bob" },
    });
    const user = userStore({ projectId: "us6" });
    const unsubscribe = user.subscribe(() => {});
    await user.settled();
    vi.useFakeTimers();

    unsubscribe();
    await vi.advanceTimersByTimeAsync(2000);

    expect(user.getSnapshot().status).toBe("loading");
  });

  it("returns a new store once its answer and its session store's are forgotten", async () => {
    applySession({
      project_id: "us7",
      user_id: "user-1",
      user: { user_id: "user-1", display: "Bob" },
    });
    const user = userStore({ projectId: "us7" });
    const unsubscribe = user.subscribe(() => {});
    await user.settled();
    vi.useFakeTimers();

    unsubscribe();
    await vi.advanceTimersByTimeAsync(2000);

    expect(userStore({ projectId: "us7" })).not.toBe(user);
  });

  it("forgets the session it follows in the same window, not one window later", async () => {
    applySession({
      project_id: "us11",
      user_id: "user-1",
      user: { user_id: "user-1", display: "Bob" },
    });
    const user = userStore({ projectId: "us11" });
    const unsubscribe = user.subscribe(() => {});
    await user.settled();
    vi.useFakeTimers();

    unsubscribe();
    await vi.advanceTimersByTimeAsync(1000);

    expect(sessionStore({ projectId: "us11" }).getSnapshot().status).toBe("loading");
  });

  it("follows the session store that a sign-out reads after the earlier one was forgotten", async () => {
    applySession({
      project_id: "us8",
      user_id: "user-1",
      user: { user_id: "user-1", display: "Bob" },
    });
    const session = sessionStore({ projectId: "us8" });
    const unsubscribe = session.subscribe(() => {});
    await session.settled();
    const user = userStore({ projectId: "us8" });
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
    applySession({
      project_id: "us9",
      user_id: "user-1",
      user: { user_id: "user-1", display: "Bob" },
    });
    const store = userStore({ projectId: "us9" });
    store.subscribe(() => {});
    await store.settled();

    applySession(null);

    await expect(store.refresh()).resolves.toMatchObject({ status: "unauthenticated", user: null });
  });
});

describe("userStore() retention", () => {
  it("keeps the session for one window after its last consumer leaves, not from the user store's release", async () => {
    applySession({
      project_id: "us12",
      user_id: "user-1",
      user: { user_id: "user-1", display: "Bob" },
    });
    const user = userStore({ projectId: "us12" });
    const unsubscribeUser = user.subscribe(() => {});
    await user.settled();
    const session = sessionStore({ projectId: "us12" });
    const unsubscribeSession = session.subscribe(() => {});
    await session.settled();
    vi.useFakeTimers();

    unsubscribeUser();
    await vi.advanceTimersByTimeAsync(900);
    unsubscribeSession();
    await vi.advanceTimersByTimeAsync(200);
    const retained = session.getSnapshot().status;
    await vi.advanceTimersByTimeAsync(800);

    expect({ retained, after: session.getSnapshot().status }).toEqual({
      retained: "authenticated",
      after: "loading",
    });
  });
});

describe("userStore() snapshots", () => {
  it("are frozen, and their user cannot be changed", async () => {
    applySession({
      project_id: "us10",
      user_id: "user-1",
      user: { user_id: "user-1", display: "Bob" },
    });
    const store = userStore({ projectId: "us10" });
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

describe("userStore() on a session answer that may not be kept", () => {
  it("reads again on a first wait when the session it bound before configuration holds no project", async () => {
    const user = userStore({});
    user.getSnapshot();
    const unsubscribe = sessionStore({}).subscribe(() => {});
    await sessionStore({}).settled();

    configureZitadel({ projectId: "us-late" });
    applySession({
      project_id: "us-late",
      user_id: "user-1",
      user: { user_id: "user-1", display: "Bob" },
    });
    const snapshot = await user.settled();

    expect(snapshot).toMatchObject({ status: "authenticated" });
    unsubscribe();
  });
});

describe("userStore() after a sign-out it did not see", () => {
  it("shows the signed-out answer to a user hook that remounts within the retention window", async () => {
    applySession({
      project_id: "us13",
      user_id: "user-1",
      user: { user_id: "user-1", display: "Bob" },
    });
    const user = userStore({ projectId: "us13" });
    const unmount = user.subscribe(() => {});
    await user.settled();
    const session = sessionStore({ projectId: "us13" });
    session.subscribe(() => {});
    await session.settled();

    unmount();
    applySession(null);
    await session.refresh();
    expect(session.getSnapshot().status).toBe("unauthenticated");

    const remounted = userStore({ projectId: "us13" });
    remounted.subscribe(() => {});
    const snapshot = await remounted.settled();

    expect(snapshot).toMatchObject({ status: "unauthenticated", user: null });
  });
});

describe("userStore() reconnects on settled() without a subscriber", () => {
  it("settled() after a sign-out it did not follow returns the signed-out answer", async () => {
    applySession({
      project_id: "us14",
      user_id: "user-1",
      user: { user_id: "user-1", display: "Bob" },
    });
    const user = userStore({ projectId: "us14" });
    await user.settled();
    applySession(null);
    await sessionStore({ projectId: "us14" }).refresh();

    const snapshot = await user.settled();

    expect(snapshot).toMatchObject({ status: "unauthenticated", user: null });
  });
});

describe("userStore() refresh flag ordering", () => {
  it("keeps isRefreshing true while a refresh started between the first read and the user view is pending", async ({
    mock,
  }) => {
    applySession({
      project_id: "us18",
      user_id: "user-1",
      user: { user_id: "user-1", display: "Bob" },
    });
    const refreshGate = { open: (): void => {} };
    const session = sessionStore({ projectId: "us18" });
    const stopSession = session.subscribe(() => {});
    const firstRead = session.settled();
    let refreshed: Promise<unknown> | undefined;
    firstRead.then(() => {
      mock.delayNextSessionReadUntil(
        new Promise<void>((resolve) => {
          refreshGate.open = resolve;
        }),
      );
      refreshed = session.refresh();
    });
    const user = userStore({ projectId: "us18" });
    const stopUser = user.subscribe(() => {});

    await vi.waitFor(() => {
      expect(refreshed).toBeDefined();
    });
    await new Promise((resolve) => setTimeout(resolve, 150));
    const whilePending = user.getSnapshot().isRefreshing;
    refreshGate.open();
    await refreshed;
    await vi.waitFor(() => {
      expect(user.getSnapshot().isRefreshing).toBe(false);
    });
    stopUser();
    stopSession();

    expect({ whilePending }).toEqual({ whilePending: true });
  });
});
