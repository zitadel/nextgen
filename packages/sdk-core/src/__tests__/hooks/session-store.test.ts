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

/**
 * A promise that stays pending until `open()` is called, for holding one session read.
 */
function createGate(): { promise: Promise<void>; open: () => void } {
  const control = { open: (): void => {} };
  const promise = new Promise<void>((resolve) => {
    control.open = resolve;
  });
  return { promise, open: () => control.open() };
}

/**
 * Leaves the store forgotten, whatever the earlier tests left on it, and with no request pending.
 */
async function forgetStore(): Promise<void> {
  vi.useFakeTimers();
  const unsubscribe = sessionStore().subscribe(() => {});
  await vi.advanceTimersByTimeAsync(1000);
  unsubscribe();
  await vi.advanceTimersByTimeAsync(1000);
}

describe("sessionStore()", () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it("reports a missing project, then reads once configureZitadel() runs", async () => {
    applySession(null);
    const store = sessionStore();
    const unsubscribe = store.subscribe(() => {});
    await vi.waitFor(() => {
      expect(store.getSnapshot().error?.code).toBe("session.no_project");
    });
    const before = store.getSnapshot();

    configureZitadel({ projectId: "sess-proj" });

    expect(store.getSnapshot()).toBe(before);
    await vi.waitFor(() => {
      expect(store.getSnapshot().status).toBe("unauthenticated");
    });
    unsubscribe();
  });

  it("starts at loading, then publishes the signed-out answer to the first subscriber", async () => {
    await forgetStore();
    vi.useRealTimers();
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

  it("makes one read when a refresh is the first thing to touch the store", async ({ mock }) => {
    await forgetStore();
    applySession(null);
    const gate = createGate();
    mock.delayNextSessionReadUntil(gate.promise);
    const store = sessionStore();

    const refreshed = store.refresh();
    await vi.advanceTimersByTimeAsync(150);

    expect(store.getSnapshot().status).toBe("loading");
    gate.open();
    await refreshed;
    expect(store.getSnapshot().status).toBe("unauthenticated");
    await vi.advanceTimersByTimeAsync(1000);
  });

  it("answers a refresh with the newest read when a later refresh replaces the read it began", async ({
    mock,
  }) => {
    await forgetStore();
    applySession(BOB);
    const gate = createGate();
    mock.delayNextSessionReadUntil(gate.promise);
    const store = sessionStore();
    const unsubscribe = store.subscribe(() => {});
    await vi.advanceTimersByTimeAsync(100);

    const first = store.refresh();
    applySession(null);
    const second = store.refresh();
    await vi.advanceTimersByTimeAsync(100);
    gate.open();

    expect((await first).status).toBe("unauthenticated");
    expect((await second).status).toBe("unauthenticated");
    unsubscribe();
  });

  it("reads again when a sign-out lands while an earlier read is still running", async ({
    mock,
  }) => {
    await forgetStore();
    applySession(BOB);
    const gate = createGate();
    mock.delayNextSessionReadUntil(gate.promise);
    const store = sessionStore();
    const unsubscribe = store.subscribe(() => {});
    applySession(null);

    document.dispatchEvent(new CustomEvent("zitadel-signout"));
    await vi.advanceTimersByTimeAsync(100);

    expect(store.getSnapshot().status).toBe("unauthenticated");
    gate.open();
    unsubscribe();
  });

  it("keeps its answer when a sign-in completes, before the sign-in has a session cookie", async () => {
    applySession(BOB);
    const store = sessionStore();
    const unsubscribe = store.subscribe(() => {});
    await store.settled();
    const before = store.getSnapshot();

    document.dispatchEvent(new CustomEvent("zitadel-flow-complete"));

    expect(store.getSnapshot()).toBe(before);
    unsubscribe();
  });

  it("answers a refresh, and keeps the answer, when a subscriber throws", async () => {
    applySession(BOB);
    const store = sessionStore();
    const unsubscribe = store.subscribe(() => {
      throw new Error("a subscriber's own bug");
    });

    const snapshot = await store.refresh();
    unsubscribe();

    expect(snapshot).toMatchObject({ status: "authenticated", error: null });
  });

  it("reads nothing when its snapshot is taken with nothing subscribed", async () => {
    await forgetStore();
    applySession(BOB);
    const store = sessionStore();

    store.getSnapshot();
    await vi.advanceTimersByTimeAsync(100);

    expect(store.getSnapshot().status).toBe("loading");
  });

  it("answers settled() with the read's answer when nothing subscribes and the read is slow", async ({
    mock,
  }) => {
    await forgetStore();
    applySession(BOB);
    const gate = createGate();
    mock.delayNextSessionReadUntil(gate.promise);
    const store = sessionStore();

    const settled = store.settled();
    await vi.advanceTimersByTimeAsync(1500);
    gate.open();
    await vi.advanceTimersByTimeAsync(100);

    expect((await settled).status).toBe("authenticated");
  });

  it("drops the answer of a read that was still running when the store was forgotten", async ({
    mock,
  }) => {
    await forgetStore();
    applySession(BOB);
    const gate = createGate();
    mock.delayNextSessionReadUntil(gate.promise);
    const store = sessionStore();
    store.subscribe(() => {})();
    await vi.advanceTimersByTimeAsync(1000);

    gate.open();
    await vi.advanceTimersByTimeAsync(150);

    expect(store.getSnapshot().status).toBe("loading");
    await vi.advanceTimersByTimeAsync(1000);
  });

  it("answers a refresh with a read of its own, not with a read that began before it", async ({
    mock,
  }) => {
    await forgetStore();
    vi.useRealTimers();
    applySession(null);
    mock.delayNextSessionReadUntil(new Promise<void>(() => {}));
    const store = sessionStore();
    const unsubscribe = store.subscribe(() => {});
    applySession(BOB);

    const snapshot = await store.refresh();
    unsubscribe();

    expect(snapshot.status).toBe("authenticated");
  });
});
