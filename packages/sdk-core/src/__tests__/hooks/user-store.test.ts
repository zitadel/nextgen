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
});
