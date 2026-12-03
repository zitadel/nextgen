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

const realSetTimeout = globalThis.setTimeout.bind(globalThis);

/**
 * Waits in real time, which stays real while a test fakes the timers of the store's hold.
 */
function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => {
    realSetTimeout(resolve, ms);
  });
}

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
  sessionStore().subscribe(() => {})();
  await vi.advanceTimersByTimeAsync(1000);
  await sleep(150);
}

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

  it("makes one read when a refresh is the first thing to touch the store", async ({ mock }) => {
    await forgetStore();
    applySession(null);
    const gate = createGate();
    mock.delayNextSessionReadUntil(gate.promise);
    const store = sessionStore();

    const refreshed = store.refresh();
    await sleep(150);

    expect(store.getSnapshot().status).toBe("loading");
    gate.open();
    await refreshed;
    expect(store.getSnapshot().status).toBe("unauthenticated");
    await vi.advanceTimersByTimeAsync(1000);
  });

  it("gives every refresh made while a read runs the one read that follows it", async ({
    mock,
  }) => {
    await forgetStore();
    applySession(null);
    const gate = createGate();
    mock.delayNextSessionReadUntil(gate.promise);
    const store = sessionStore();
    const unsubscribe = store.subscribe(() => {});

    const first = store.refresh();
    const second = store.refresh();

    expect(second).toBe(first);
    gate.open();
    await first;
    expect(store.getSnapshot().status).toBe("unauthenticated");
    unsubscribe();
    await vi.advanceTimersByTimeAsync(1000);
  });

  it("makes a refresh wait for the next read when it comes while the queued read runs", async ({
    mock,
  }) => {
    await forgetStore();
    applySession(null);
    const gateA = createGate();
    const gateB = createGate();
    mock.delayNextSessionReadUntil(gateA.promise);
    const store = sessionStore();
    const unsubscribe = store.subscribe(() => {});
    await sleep(150);
    mock.delayNextSessionReadUntil(gateB.promise);
    const first = store.refresh();
    gateA.open();
    await vi.waitFor(() => {
      expect(store.getSnapshot().isRefreshing).toBe(true);
    });

    const second = store.refresh();

    expect(second).not.toBe(first);
    gateB.open();
    await second;
    unsubscribe();
    await vi.advanceTimersByTimeAsync(1000);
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
    await sleep(150);

    expect(store.getSnapshot().status).toBe("loading");
    await vi.advanceTimersByTimeAsync(1000);
  });
});
