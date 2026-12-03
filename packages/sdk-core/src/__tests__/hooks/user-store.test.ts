import { configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { afterEach, describe, expect, vi } from "vitest";

import { sessionStore, userStore } from "../../session.js";

const PROJECT_ID = "user-proj";

configureZitadel({ projectId: PROJECT_ID });

const BOB = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", display: "Bob" },
};

describe("userStore()", () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it("hands the same loading snapshot to a hydrating render as it holds before any read", () => {
    const store = userStore();

    expect(store.getServerSnapshot()).toBe(store.getSnapshot());
  });

  it("starts at loading, then publishes the signed-out answer to the first subscriber", async () => {
    applySession(null);
    const store = userStore();
    const seen: string[] = [];
    const unsubscribe = store.subscribe((snapshot) => {
      seen.push(snapshot.status);
    });

    await store.settled();
    unsubscribe();

    expect(store.getServerSnapshot().status).toBe("loading");
    expect(seen).toContain("unauthenticated");
  });

  it("returns the same store to every caller", () => {
    expect(userStore()).toBe(userStore());
  });

  it("publishes the signed-in user from the session's answer", async () => {
    applySession(BOB);
    const store = userStore();
    const unsubscribe = store.subscribe(() => {});

    const snapshot = await store.refresh();
    unsubscribe();

    expect(snapshot.user).toMatchObject({ userId: "user-1", display: "Bob" });
  });

  it("shares one session read with the session store", async () => {
    applySession(BOB);
    const session = sessionStore();
    const unsubscribe = session.subscribe(() => {});
    await session.refresh();
    const user = userStore();

    const snapshot = await user.refresh();
    unsubscribe();

    expect(snapshot.status).toBe("authenticated");
  });

  it("follows a refresh of the session", async () => {
    applySession(null);
    const store = userStore();
    const seen: string[] = [];
    const unsubscribe = store.subscribe((snapshot) => {
      seen.push(snapshot.status);
    });
    await store.settled();

    applySession(BOB);
    await store.refresh();
    unsubscribe();

    expect(seen.at(-1)).toBe("authenticated");
  });
  it("a user hook that remounts within the hold reads a sign-out it missed", async () => {
    applySession(BOB);
    const session = sessionStore().subscribe(() => {});
    const first = userStore().subscribe(() => {});
    await sessionStore().refresh();
    first();
    applySession(null);
    await sessionStore().refresh();

    const seen = userStore().getSnapshot();
    session();

    expect(seen.user).toBeNull();
  });

  it("a settled user view reflects a sign-out made after it was read", async () => {
    applySession(BOB);
    const store = userStore();
    await store.settled();

    applySession(null);
    await sessionStore().refresh();
    const snapshot = await store.settled();

    expect(snapshot.user).toBeNull();
  });

  it("reads nothing when its snapshot is taken with nothing subscribed", async () => {
    vi.useFakeTimers();
    const store = userStore();
    const unsubscribe = store.subscribe(() => {});
    await vi.advanceTimersByTimeAsync(1000);
    unsubscribe();
    await vi.advanceTimersByTimeAsync(3000);
    applySession(BOB);

    store.getSnapshot();
    await vi.advanceTimersByTimeAsync(100);

    expect(store.getSnapshot().status).toBe("loading");
  });

  it("keeps the refreshing flag set while a session read started after the first answer is pending", async () => {
    applySession(BOB);
    const user = userStore();
    const unsubscribe = user.subscribe(() => {});
    await user.settled();

    applySession(null);
    const pending = sessionStore().refresh();

    expect(user.getSnapshot().isRefreshing).toBe(true);
    await pending;
    unsubscribe();
  });
});
