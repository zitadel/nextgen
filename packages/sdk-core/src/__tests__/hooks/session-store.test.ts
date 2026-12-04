import {
  configureZitadel,
  ZITADEL_CONFIGURED_EVENT,
  type ZitadelProject,
} from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { describe, expect, vi } from "vitest";

import { sessionStore, type ZitadelSessionSnapshot } from "../../session.js";

const BOB = {
  project_id: "sess-proj",
  user_id: "user-1",
  user: { user_id: "user-1", display: "Bob" },
};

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
 * `it` with the project configured, so a test reads the session even when it runs on its own. The
 * configuration is write-once, so configuring the same project again changes nothing.
 */
const whenConfigured = it.extend<{ project: ZitadelProject }>({
  project: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
    async ({}, use) => {
      await use(configureZitadel({ projectId: "sess-proj" }));
    },
    { auto: true },
  ],
});

describe("sessionStore()", () => {
  it("reads nothing more when a later subscriber finds a failed read", async () => {
    applySession(null);
    const store = sessionStore();
    const first = store.subscribe(() => {});
    await vi.waitFor(() => {
      expect(store.getSnapshot().status).toBe("error");
    });
    const failure = store.getSnapshot();

    const later = store.subscribe(() => {});
    const snapshot = store.getSnapshot();
    later();
    first();

    expect(snapshot).toBe(failure);
  });

  it("reports a missing project, then reads once configureZitadel() runs", async () => {
    applySession(null);
    const store = sessionStore();
    const unsubscribe = store.subscribe(() => {});
    await vi.waitFor(() => {
      expect(store.getSnapshot()).toMatchObject({
        status: "error",
        session: null,
        error: { code: "session.no_project" },
      });
    });
    const before = store.getSnapshot();

    configureZitadel({ projectId: "sess-proj" });

    expect(store.getSnapshot()).toBe(before);
    await vi.waitFor(() => {
      expect(store.getSnapshot().status).toBe("unauthenticated");
    });
    unsubscribe();
  });

  whenConfigured("publishes the answer of a read to its subscribers", async () => {
    applySession(null);
    const store = sessionStore();
    const seen: string[] = [];
    const unsubscribe = store.subscribe((snapshot) => {
      seen.push(snapshot.status);
    });

    await store.refresh();
    unsubscribe();

    expect(store.getServerSnapshot().status).toBe("loading");
    expect(seen).toContain("unauthenticated");
  });

  whenConfigured("returns the same store to every caller", () => {
    expect(sessionStore()).toBe(sessionStore());
  });

  whenConfigured("shows a sign-in after a refresh", async () => {
    applySession(null);
    const store = sessionStore();
    const unsubscribe = store.subscribe(() => {});
    await store.settled();

    applySession(BOB);
    const snapshot = await store.refresh();
    unsubscribe();

    expect(snapshot).toMatchObject({ status: "authenticated", session: { display: "Bob" } });
  });

  whenConfigured("keeps the same session object when a refresh finds the same user", async () => {
    applySession(BOB);
    const store = sessionStore();
    const unsubscribe = store.subscribe(() => {});
    const first = await store.settled();

    const second = await store.refresh();
    unsubscribe();

    expect(second).toMatchObject({ status: "authenticated", session: first.session });
    expect(second.session).toBe(first.session);
  });

  whenConfigured("keeps its answer after the last subscriber leaves", async () => {
    applySession(BOB);
    const store = sessionStore();
    const unsubscribe = store.subscribe(() => {});
    await store.settled();
    vi.useFakeTimers();

    unsubscribe();
    await vi.advanceTimersByTimeAsync(5000);
    vi.useRealTimers();

    expect(store.getSnapshot().status).toBe("authenticated");
  });

  whenConfigured("sees a sign-out while nothing subscribes", async () => {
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

  whenConfigured(
    "refuses a subscriber's change to the identity, so every other subscriber reads the same one",
    async () => {
      applySession(BOB);
      const store = sessionStore();
      const unsubscribe = store.subscribe(() => {});
      await store.refresh();

      const identity = store.getSnapshot().session ?? {};
      const changed = Reflect.set(identity, "display", "Mallory");

      unsubscribe();
      expect(changed).toBe(false);
      expect(store.getSnapshot().session?.display).toBe("Bob");
    },
  );

  whenConfigured("makes one read for a refresh", async ({ mock }) => {
    applySession(BOB);
    mock.refuseNextSessionRead(502, { error: "boom" });

    const snapshot = await sessionStore().refresh();

    expect(snapshot.error?.code).toBe("session.read_failed");
  });

  whenConfigured(
    "answers a refresh with the newest read when a later refresh replaces the read it began",
    async ({ mock }) => {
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
    },
  );

  whenConfigured(
    "reads again when a sign-out lands while an earlier read is still running",
    async ({ mock }) => {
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
    },
  );

  whenConfigured(
    "reads nothing more when a project is configured while it already holds an answer",
    async ({ mock }) => {
      applySession(BOB);
      const store = sessionStore();
      const unsubscribe = store.subscribe(() => {});
      await store.settled();
      mock.refuseNextSessionRead(502, { error: "boom" });

      document.dispatchEvent(new Event(ZITADEL_CONFIGURED_EVENT));
      const snapshot = await store.refresh();
      unsubscribe();

      expect(snapshot.error?.code).toBe("session.read_failed");
    },
  );

  whenConfigured(
    "keeps its answer when a sign-in completes, before the sign-in has a session cookie",
    async () => {
      applySession(BOB);
      const store = sessionStore();
      const unsubscribe = store.subscribe(() => {});
      await store.settled();
      const before = store.getSnapshot();

      document.dispatchEvent(new CustomEvent("zitadel-flow-complete"));

      expect(store.getSnapshot()).toBe(before);
      unsubscribe();
    },
  );

  whenConfigured("answers a refresh, and keeps the answer, when a subscriber throws", async () => {
    applySession(BOB);
    const store = sessionStore();
    const unsubscribe = store.subscribe(() => {
      throw new Error("a subscriber's own bug");
    });

    const snapshot = await store.refresh();
    unsubscribe();

    expect(snapshot).toMatchObject({ status: "authenticated", error: null });
  });

  whenConfigured(
    "reads nothing when its snapshot is taken with nothing subscribed",
    async ({ mock }) => {
      applySession(BOB);
      mock.refuseNextSessionRead(502, { error: "boom" });
      const store = sessionStore();

      store.getSnapshot();
      const snapshot = await store.refresh();

      expect(snapshot.error?.code).toBe("session.read_failed");
    },
  );

  whenConfigured(
    "keeps the last answer when a refresh fails, and reports the failure beside it",
    async ({ mock }) => {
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
    },
  );

  whenConfigured(
    "answers a refresh with the newest read when a subscriber refreshes while it is notified",
    async ({ mock, worker }) => {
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
    },
  );

  whenConfigured(
    "answers a refresh with a read of its own, not with a read that began before it",
    async ({ mock }) => {
      applySession(null);
      mock.delayNextSessionReadUntil(new Promise<void>(() => {}));
      const store = sessionStore();
      void store.refresh();
      applySession(BOB);

      const snapshot = await store.refresh();

      expect(snapshot.status).toBe("authenticated");
    },
  );

  whenConfigured(
    "answers settled() with the refresh's answer when a subscriber calls it while it is notified",
    async () => {
      applySession(null);
      const store = sessionStore();
      await store.refresh();
      applySession(BOB);
      const nested: { settled?: Promise<ZitadelSessionSnapshot> } = {};
      const unsubscribe = store.subscribe((snapshot) => {
        if (snapshot.isRefreshing && !nested.settled) {
          nested.settled = store.settled();
        }
      });

      await store.refresh();
      unsubscribe();

      await expect(nested.settled).resolves.toMatchObject({
        status: "authenticated",
        isRefreshing: false,
      });
    },
  );

  whenConfigured("hands a new subscriber the current snapshot at once", async () => {
    const store = sessionStore();
    await store.settled();
    const seen: { first?: ZitadelSessionSnapshot } = {};

    const unsubscribe = store.subscribe((snapshot) => {
      seen.first ??= snapshot;
    });
    unsubscribe();

    expect(seen.first).toBe(store.getSnapshot());
  });

  whenConfigured(
    "answers a refresh whose read never answers with the read that replaced it",
    async ({ mock }) => {
      applySession(null);
      mock.delayNextSessionReadUntil(new Promise<void>(() => {}));
      const store = sessionStore();
      const first = store.refresh();
      applySession(BOB);

      await store.refresh();

      await expect(first).resolves.toMatchObject({ status: "authenticated" });
    },
  );
});
