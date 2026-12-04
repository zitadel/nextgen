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

configureZitadel({ projectId: "sess-proj" });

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

describe("sessionStore()", () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it("reports a failed first read as an error, not as signed out", async ({ mock }) => {
    applySession(BOB);
    mock.refuseNextSessionRead(502, { error: "boom" });

    const snapshot = await sessionStore().settled();

    expect(snapshot).toMatchObject({
      status: "error",
      session: null,
      error: { code: "session.read_failed" },
    });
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

  it("keeps its answer after the last subscriber leaves", async () => {
    applySession(BOB);
    vi.useFakeTimers();
    const store = sessionStore();
    const unsubscribe = store.subscribe(() => {});
    await vi.waitFor(() => {
      expect(store.getSnapshot().status).toBe("authenticated");
    });

    unsubscribe();
    await vi.advanceTimersByTimeAsync(5000);

    expect(store.getSnapshot().status).toBe("authenticated");
  });

  it("sees a sign-out while nothing subscribes", async () => {
    applySession(BOB);
    const store = sessionStore();
    const unsubscribe = store.subscribe(() => {});
    await store.settled();
    unsubscribe();

    applySession(null);
    document.dispatchEvent(new Event("zitadel-signout"));
    const snapshot = await store.settled();

    expect(snapshot.status).toBe("unauthenticated");
  });

  it("keeps the last answer when a refresh fails, and reports the failure beside it", async ({
    mock,
  }) => {
    applySession(BOB);
    const store = sessionStore();
    const before = await store.refresh();
    mock.refuseNextSessionRead(502, { error: "boom" });

    const snapshot = await store.refresh();

    expect(snapshot).toMatchObject({
      status: "authenticated",
      session: before.session,
      error: { code: "session.read_failed" },
      isRefreshing: false,
    });
  });

  it("answers a refresh with the newest read when a subscriber refreshes while it is notified", async ({
    mock,
    worker,
  }) => {
    applySession(BOB);
    const store = sessionStore();
    await store.refresh();
    const gate = createGate();
    mock.delayNextSessionReadUntil(gate.promise);
    worker.events.on("response:mocked", gate.open);
    const nested = { started: false };
    const unsubscribe = store.subscribe((snapshot) => {
      if (snapshot.isRefreshing && !nested.started) {
        nested.started = true;
        void store.refresh();
      }
    });

    const snapshot = await store.refresh();
    unsubscribe();
    worker.events.removeListener("response:mocked", gate.open);

    expect(snapshot).toMatchObject({ status: "authenticated", isRefreshing: false });
  });

  it("answers a refresh with a read of its own, not with a read that began before it", async ({
    mock,
  }) => {
    applySession(null);
    mock.delayNextSessionReadUntil(new Promise<void>(() => {}));
    const store = sessionStore();
    void store.refresh();
    applySession(BOB);

    const snapshot = await store.refresh();

    expect(snapshot.status).toBe("authenticated");
  });

  it("answers a refresh whose read never answers with the read that replaced it", async ({
    mock,
  }) => {
    applySession(null);
    mock.delayNextSessionReadUntil(new Promise<void>(() => {}));
    const store = sessionStore();
    const first = store.refresh();
    applySession(BOB);

    await store.refresh();

    await expect(first).resolves.toMatchObject({ status: "authenticated" });
  });
});
