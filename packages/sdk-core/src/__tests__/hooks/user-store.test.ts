import { configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { afterEach, describe, expect, vi } from "vitest";

import {
  createSessionStore,
  createUserStore,
  sessionStore,
  userStore,
  userStoreOf,
  type ZitadelSessionStore,
  type ZitadelUserSnapshot,
  type ZitadelUserStore,
} from "../../session.js";

const PROJECT = configureZitadel({ projectId: "user-proj" });

const BOB = {
  project_id: "user-proj",
  user_id: "user-1",
  user: { user_id: "user-1", display: "Bob" },
};

/**
 * `it` with a session store of the test's own and its user view, so a test starts with no answer
 * whatever the others did.
 */
const test = it.extend<{ session: ZitadelSessionStore; user: ZitadelUserStore }>({
  // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
  session: async ({}, use) => {
    await use(createSessionStore({ config: () => PROJECT, events: new EventTarget() }));
  },
  user: async ({ session }, use) => {
    await use(createUserStore(session));
  },
});

describe("userStore()", () => {
  it("returns the same store to every caller", () => {
    expect(userStore()).toBe(userStore());
  });
});

describe("userStoreOf()", () => {
  test("is the page's user store for the page's session store", () => {
    expect(userStoreOf(sessionStore())).toBe(userStore());
  });

  test("gives the same user store to the same session store, and another to another", ({
    session,
  }) => {
    const other = createSessionStore({ config: () => PROJECT, events: new EventTarget() });

    expect(userStoreOf(session)).toBe(userStoreOf(session));
    expect(userStoreOf(other)).not.toBe(userStoreOf(session));
  });
});

describe("createUserStore()", () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  test("hands the same loading snapshot to a hydrating render as it holds before any read", ({
    user,
  }) => {
    expect(user.getServerSnapshot()).toBe(user.getSnapshot());
  });

  test("starts at loading, then publishes the signed-out answer to the first subscriber", async ({
    user,
  }) => {
    applySession(null);
    const seen: string[] = [];
    const unsubscribe = user.subscribe((snapshot) => {
      seen.push(snapshot.status);
    });

    await user.settled();
    unsubscribe();

    expect(seen).toEqual(["loading", "unauthenticated"]);
  });

  test("publishes the signed-in user from the session's answer", async ({ user }) => {
    applySession(BOB);
    const unsubscribe = user.subscribe(() => {});

    const snapshot = await user.refresh();
    unsubscribe();

    expect(snapshot.user).toMatchObject({ userId: "user-1", display: "Bob" });
  });

  test("shares one session read with the session store", async ({ session, user }) => {
    applySession(BOB);
    const unsubscribe = session.subscribe(() => {});
    await session.refresh();

    const snapshot = await user.refresh();
    unsubscribe();

    expect(snapshot.user).toBe(session.getSnapshot().session);
  });

  test("follows a refresh of the session", async ({ user }) => {
    applySession(null);
    const seen: string[] = [];
    const unsubscribe = user.subscribe((snapshot) => {
      seen.push(snapshot.status);
    });
    await user.settled();

    applySession(BOB);
    await user.refresh();
    unsubscribe();

    expect(seen.at(-1)).toBe("authenticated");
  });

  test("a user hook that remounts reads a sign-out it missed", async ({ session, user }) => {
    applySession(BOB);
    const kept = session.subscribe(() => {});
    const first = user.subscribe(() => {});
    await session.refresh();
    first();
    applySession(null);
    await session.refresh();

    const seen = user.getSnapshot();
    kept();

    expect(seen.user).toBeNull();
  });

  test("a settled user view reflects a sign-out made after it was read", async ({
    session,
    user,
  }) => {
    applySession(BOB);
    const before = await user.refresh();
    expect(before.user).toMatchObject({ userId: "user-1", display: "Bob" });

    applySession(null);
    await session.refresh();
    const snapshot = await user.settled();

    expect(snapshot.user).toBeNull();
  });

  test("reads nothing when its snapshot is taken", async ({ user, mock }) => {
    applySession(BOB);
    mock.refuseNextSessionRead(502, { error: "boom" });

    user.getSnapshot();
    const snapshot = await user.refresh();

    expect(snapshot.error?.code).toBe("session.read_failed");
  });

  test("keeps the refreshing flag set while a session read started after the first answer is pending", async ({
    session,
    user,
  }) => {
    applySession(BOB);
    const unsubscribe = user.subscribe(() => {});
    await user.settled();

    applySession(null);
    const pending = session.refresh();

    expect(user.getSnapshot().isRefreshing).toBe(true);
    await pending;
    unsubscribe();
  });

  test("hands a new subscriber the current snapshot at once", async ({ user }) => {
    await user.settled();
    const seen: { first?: ZitadelUserSnapshot } = {};

    const unsubscribe = user.subscribe((snapshot) => {
      seen.first ??= snapshot;
    });
    unsubscribe();

    expect(seen.first).toBe(user.getSnapshot());
  });
});
