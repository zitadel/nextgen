import { configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { afterEach, describe, expect, vi } from "vitest";

import { sessionStore } from "../../session.js";

const BOB = {
  project_id: "sess-proj",
  user_id: "user-1",
  user: { user_id: "user-1", display: "Bob" },
};

describe("sessionStore()", () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it("starts at loading, then publishes the signed-out answer to the first subscriber", async () => {
    configureZitadel({ projectId: "sess-proj" });
    applySession(null);
    const store = sessionStore();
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
    expect(sessionStore()).toBe(sessionStore());
  });

  it("shows a sign-in after a refresh", async () => {
    applySession(null);
    const store = sessionStore();
    const unsubscribe = store.subscribe(() => {});
    await store.settled();

    applySession(BOB);
    const snapshot = await store.refresh();
    unsubscribe();

    expect(snapshot).toMatchObject({ status: "authenticated", session: { display: "Bob" } });
  });

  it("forgets its answer one second after the last subscriber leaves", async () => {
    applySession(BOB);
    vi.useFakeTimers();
    const store = sessionStore();
    const unsubscribe = store.subscribe(() => {});
    await vi.waitFor(() => {
      expect(store.getSnapshot().status).toBe("authenticated");
    });

    unsubscribe();
    await vi.advanceTimersByTimeAsync(1000);

    expect(store.getSnapshot().status).toBe("loading");
  });

  it("keeps the answer a subscriber that comes back within the second still sees", async () => {
    applySession(BOB);
    vi.useFakeTimers();
    const store = sessionStore();
    const unsubscribe = store.subscribe(() => {});
    await vi.waitFor(() => {
      expect(store.getSnapshot().status).toBe("authenticated");
    });

    unsubscribe();
    await vi.advanceTimersByTimeAsync(500);
    const again = store.subscribe(() => {});

    expect(store.getSnapshot().status).toBe("authenticated");
    again();
  });

  it("refuses a subscriber's change to the identity, so every other subscriber reads the same one", async () => {
    applySession(BOB);
    const store = sessionStore();
    const unsubscribe = store.subscribe(() => {});
    await vi.waitFor(() => {
      expect(store.getSnapshot().status).toBe("authenticated");
    });

    const identity = store.getSnapshot().session ?? {};
    const changed = Reflect.set(identity, "display", "Mallory");

    unsubscribe();
    expect(changed).toBe(false);
    expect(store.getSnapshot().session?.display).toBe("Bob");
  });
});
