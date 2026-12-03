import { configureZitadel, ZITADEL_CONFIGURED_EVENT } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { it as mockIt, type SetupWorker } from "@zitadel/api-mock/vitest-browser";
import { describe, expect, vi } from "vitest";

import { getSession, sessionStore } from "../../session.js";

const BOB = {
  project_id: "sess-proj",
  user_id: "user-1",
  user: { user_id: "user-1", display: "Bob" },
};

/**
 * Leaves the store forgotten after every test, with no read still running, so the next test starts cold.
 * It waits for the store's answer in real time first, so no request of this test is still on its way to
 * the mock when the next test sets up its own.
 */
const it = mockIt.extend<{ forgetSession: undefined }>({
  forgetSession: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
    async ({}, use) => {
      await use(undefined);
      vi.useRealTimers();
      const store = sessionStore();
      const hold = store.subscribe(() => {});
      await store.settled();
      vi.useFakeTimers();
      hold();
      await vi.advanceTimersByTimeAsync(1000);
      vi.useRealTimers();
    },
    { auto: true },
  ],
});

/**
 * A promise that stays pending until `open()` is called, for holding one session read.
 *
 * @returns The promise and the function that resolves it.
 */
function createGate(): { promise: Promise<void>; open: () => void } {
  const control = {
    open: (): void => {},
  };
  const promise = new Promise<void>((resolve) => {
    control.open = resolve;
  });
  return {
    promise,
    open: () => {
      control.open();
    },
  };
}

/**
 * Resolves once the mock has answered the next session read.
 *
 * @param worker - The mock's service worker.
 * @returns A promise that resolves when the answer is sent.
 */
function nextSessionAnswer(worker: SetupWorker): Promise<void> {
  return new Promise<void>((resolve) => {
    const listener = ({ request }: { request: Request }): void => {
      if (new URL(request.url).pathname.endsWith("/sessions/me")) {
        worker.events.removeListener("response:mocked", listener);
        resolve();
      }
    };
    worker.events.on("response:mocked", listener);
  });
}

describe("sessionStore()", () => {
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

  it("keeps the same session object when a refresh finds the same user", async () => {
    applySession(BOB);
    const store = sessionStore();
    const unsubscribe = store.subscribe(() => {});
    const first = await store.settled();

    const second = await store.refresh();
    unsubscribe();

    expect(second).toMatchObject({ status: "authenticated", session: first.session });
    expect(second.session).toBe(first.session);
  });

  it("forgets its answer one second after the last subscriber leaves", async () => {
    applySession(BOB);
    const store = sessionStore();
    const unsubscribe = store.subscribe(() => {});
    await store.settled();
    vi.useFakeTimers();

    unsubscribe();
    await vi.advanceTimersByTimeAsync(1000);

    expect(store.getSnapshot().status).toBe("loading");
  });

  it("keeps the answer a subscriber that comes back within the second still sees", async () => {
    applySession(BOB);
    const store = sessionStore();
    const unsubscribe = store.subscribe(() => {});
    await store.settled();
    vi.useFakeTimers();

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
    await store.settled();

    const identity = store.getSnapshot().session ?? {};
    const changed = Reflect.set(identity, "display", "Mallory");

    unsubscribe();
    expect(changed).toBe(false);
    expect(store.getSnapshot().session?.display).toBe("Bob");
  });

  it("makes one read when a refresh is the first thing to touch the store", async ({ mock }) => {
    applySession(BOB);
    mock.refuseNextSessionRead(502, { error: "boom" });

    const snapshot = await sessionStore().refresh();

    expect(snapshot.error?.code).toBe("session.read_failed");
  });

  it("answers a refresh with the newest read when a later refresh replaces the read it began", async ({
    mock,
  }) => {
    applySession(BOB);
    const gate = createGate();
    mock.delayNextSessionReadUntil(gate.promise);
    const store = sessionStore();
    const unsubscribe = store.subscribe(() => {});

    const first = store.refresh();
    applySession(null);
    const second = store.refresh();
    gate.open();

    expect((await first).status).toBe("unauthenticated");
    expect((await second).status).toBe("unauthenticated");
    unsubscribe();
  });

  it("reads again when a sign-out lands while an earlier read is still running", async ({
    mock,
  }) => {
    applySession(BOB);
    const gate = createGate();
    mock.delayNextSessionReadUntil(gate.promise);
    const store = sessionStore();
    const unsubscribe = store.subscribe(() => {});
    applySession(null);

    document.dispatchEvent(new CustomEvent("zitadel-signout"));

    await vi.waitFor(() => {
      expect(store.getSnapshot().status).toBe("unauthenticated");
    });
    gate.open();
    unsubscribe();
  });

  it("reads nothing more when a project is configured while it already holds an answer", async ({
    mock,
  }) => {
    applySession(BOB);
    const store = sessionStore();
    const unsubscribe = store.subscribe(() => {});
    await store.settled();
    mock.refuseNextSessionRead(502, { error: "boom" });

    document.dispatchEvent(new Event(ZITADEL_CONFIGURED_EVENT));
    const snapshot = await store.refresh();
    unsubscribe();

    expect(snapshot.error?.code).toBe("session.read_failed");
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

  it("reads nothing when its snapshot is taken with nothing subscribed", async ({ mock }) => {
    applySession(BOB);
    mock.refuseNextSessionRead(502, { error: "boom" });
    const store = sessionStore();

    store.getSnapshot();
    const snapshot = await store.refresh();

    expect(snapshot.error?.code).toBe("session.read_failed");
  });

  it("answers settled() with the read's answer when nothing subscribes and the read is slow", async ({
    mock,
  }) => {
    applySession(BOB);
    const gate = createGate();
    mock.delayNextSessionReadUntil(gate.promise);
    const store = sessionStore();
    vi.useFakeTimers();

    const settled = store.settled();
    await vi.advanceTimersByTimeAsync(1500);
    gate.open();

    expect((await settled).status).toBe("authenticated");
  });

  it("drops the answer of a read that was still running when the store was forgotten", async ({
    mock,
    worker,
  }) => {
    applySession(BOB);
    const gate = createGate();
    mock.delayNextSessionReadUntil(gate.promise);
    const store = sessionStore();
    vi.useFakeTimers();
    store.subscribe(() => {})();
    await vi.advanceTimersByTimeAsync(1000);
    vi.useRealTimers();
    const answered = nextSessionAnswer(worker);

    gate.open();
    await answered;
    await getSession({ projectId: "sess-proj" });

    expect(store.getSnapshot().status).toBe("loading");
  });

  it("answers a refresh with a read of its own, not with a read that began before it", async ({
    mock,
  }) => {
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
