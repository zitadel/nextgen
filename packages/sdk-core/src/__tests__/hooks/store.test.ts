import { describe, expect, it, vi } from "vitest";

import { ZITADEL_SESSION_STALE_EVENT, type ZitadelSessionStaleDetail } from "@zitadel/api/config";

import { ZITADEL_SESSION_CHANGED_EVENT } from "../../config.js";
import { createStore, type ZitadelStore, type ZitadelStoreDefinition } from "../../hooks/store.js";

/**
 * The snapshot of the stores in this file: where the read stands, and the answer.
 */
interface Answer {
  /**
   * Where the read stands.
   */
  readonly status: "loading" | "ready" | "error";
  /**
   * The answer, or `null` before the first one.
   */
  readonly value: string | null;
}

/**
 * The project every store in this file reads for.
 */
const PROJECT = { projectId: "store-proj", proxyPath: "/__nextgen" };

/**
 * The event `signOut()` fires when it found no session to end.
 *
 * @param askedAt - When `signOut()` asked the server, as a `performance.now()` timestamp.
 * @param projectId - The project it asked about.
 * @returns The event.
 */
function noSession(askedAt: number, projectId = PROJECT.projectId): Event {
  return new CustomEvent<ZitadelSessionStaleDetail>(ZITADEL_SESSION_STALE_EVENT, {
    detail: { projectId, askedAt },
  });
}

/**
 * The definition of the stores in this file: each read that starts adds the function that answers
 * it to `reads`, in the order the reads started.
 *
 * @param reads - Where each read adds the function that answers it.
 * @returns The definition.
 */
function waitingDefinition(reads: Array<(value: string) => void>): ZitadelStoreDefinition<Answer> {
  return {
    loading: { status: "loading", value: null },
    read: () => {
      return new Promise<Answer>((resolve) => {
        reads.push((value) => {
          resolve({ status: "ready", value });
        });
      });
    },
    failed: (previous) => {
      return { status: "error", value: previous.value };
    },
  };
}

/**
 * `it` with a store of the test's own whose reads wait for the test: each read that starts adds the
 * function that answers it to `reads`, in the order the reads started. `releasable` is such a store
 * that is released once unused and does not read on a sign-out, as an account store is; `events`
 * is where both hear the page's events.
 */
const test = it.extend<{
  events: EventTarget;
  reads: Array<(value: string) => void>;
  releasable: ZitadelStore<Answer>;
  store: ZitadelStore<Answer>;
}>({
  // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
  events: async ({}, use) => {
    await use(new EventTarget());
  },
  // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
  reads: async ({}, use) => {
    await use([]);
  },
  releasable: async ({ reads, events }, use) => {
    await use(
      createStore<Answer>(
        {
          ...waitingDefinition(reads),
          readsOnSessionChange: false,
          mounted: () => {
            return () => {};
          },
        },
        { config: () => PROJECT, events },
      ),
    );
  },
  store: async ({ reads, events }, use) => {
    await use(createStore<Answer>(waitingDefinition(reads), { config: () => PROJECT, events }));
  },
});

/**
 * Lets the store's last subscriber leave and waits out nanostores' unmount delay, so a store that is
 * released once unused is released.
 *
 * @param unsubscribe - The last subscriber's function that stops listening.
 */
async function leaveForGood(unsubscribe: () => void): Promise<void> {
  vi.useFakeTimers();
  unsubscribe();
  await vi.advanceTimersByTimeAsync(5000);
  vi.useRealTimers();
}

/**
 * Waits until the store has started the given number of reads.
 *
 * @param reads - The reads the store started.
 * @param count - How many reads to wait for.
 */
async function started(reads: readonly unknown[], count: number): Promise<void> {
  await vi.waitFor(() => {
    expect(reads).toHaveLength(count);
  });
}

describe("createStore()", () => {
  test("answers a refresh, and keeps the answer, when a subscriber throws", async ({
    store,
    reads,
  }) => {
    const unsubscribe = store.subscribe((snapshot) => {
      if (snapshot.status === "ready") {
        throw new Error("a subscriber's own bug");
      }
    });

    const refreshed = store.refresh();
    await started(reads, 2);
    reads[1]?.("alice");
    const snapshot = await refreshed;
    unsubscribe();

    expect(snapshot).toEqual({ status: "ready", value: "alice" });
  });

  test("answers a refresh whose read never answers with the read that replaced it", async ({
    store,
    reads,
  }) => {
    const first = store.refresh();
    await started(reads, 1);
    const second = store.refresh();
    await started(reads, 2);

    reads[1]?.("newer");
    await second;

    await expect(first).resolves.toEqual({ status: "ready", value: "newer" });
  });

  test("keeps the newer answer when an older read answers last", async ({ store, reads }) => {
    const older = store.refresh();
    await started(reads, 1);
    const newer = store.refresh();
    await started(reads, 2);

    reads[1]?.("newer");
    await newer;
    reads[0]?.("older");
    await older;

    expect(store.getSnapshot().value).toBe("newer");
  });

  test("keeps its answer after the unmount delay when it is never released", async ({
    store,
    reads,
  }) => {
    const unsubscribe = store.subscribe(() => {});
    await started(reads, 1);
    reads[0]?.("alice");
    await store.settled();

    await leaveForGood(unsubscribe);

    expect(store.getSnapshot()).toEqual({ status: "ready", value: "alice" });
  });

  test("reads again on its next subscriber once released", async ({ releasable, reads }) => {
    const first = releasable.subscribe(() => {});
    await started(reads, 1);
    reads[0]?.("alice");
    await releasable.settled();
    await leaveForGood(first);

    const second = releasable.subscribe(() => {});
    await started(reads, 2);
    second();

    expect(reads).toHaveLength(2);
  });

  test("never publishes the answer of a read that was running when it was released", async ({
    releasable,
    reads,
  }) => {
    const first = releasable.subscribe(() => {});
    await started(reads, 1);
    await leaveForGood(first);
    const seen: Array<string | null> = [];
    const second = releasable.subscribe((snapshot) => {
      seen.push(snapshot.value);
    });
    await started(reads, 2);

    reads[0]?.("late");
    reads[1]?.("fresh");
    await releasable.settled();
    second();

    expect(seen).toEqual([null, "fresh"]);
  });

  test("holds its signed-out answer on zitadel-session-stale, without a read", async ({
    events,
    reads,
  }) => {
    const answering = createStore<Answer>(
      { ...waitingDefinition(reads), signedOut: () => ({ status: "ready", value: null }) },
      { config: () => PROJECT, events },
    );
    const first = answering.settled();
    await started(reads, 1);
    reads[0]?.("alice");
    await first;

    events.dispatchEvent(noSession(performance.now()));

    expect([await answering.settled(), reads.length]).toEqual([
      { status: "ready", value: null },
      1,
    ]);
  });

  test("never publishes the answer of a read that was running on zitadel-session-stale", async ({
    events,
    reads,
  }) => {
    const answering = createStore<Answer>(
      { ...waitingDefinition(reads), signedOut: () => ({ status: "ready", value: null }) },
      { config: () => PROJECT, events },
    );
    const seen: Answer[] = [];
    const interrupted = answering.refresh();
    const unsubscribe = answering.subscribe((snapshot) => {
      seen.push(snapshot);
    });
    await started(reads, 1);

    events.dispatchEvent(noSession(performance.now()));
    const answered = await interrupted;
    const later = answering.refresh();
    await started(reads, 2);
    reads[0]?.("alice");
    reads[1]?.("bob");
    await later;
    unsubscribe();

    expect([answered, seen]).toEqual([
      { status: "ready", value: null },
      [
        { status: "loading", value: null },
        { status: "ready", value: null },
        { status: "ready", value: "bob" },
      ],
    ]);
  });

  test.for([
    { when: "signOut() asked before the read started", event: () => noSession(0) },
    {
      when: "signOut() asked about another project",
      event: () => noSession(performance.now(), "other-proj"),
    },
  ])(
    "keeps the answer of a read on zitadel-session-stale when $when",
    async ({ event }, { events, reads }) => {
      const answering = createStore<Answer>(
        { ...waitingDefinition(reads), signedOut: () => ({ status: "ready", value: null }) },
        { config: () => PROJECT, events },
      );
      const running = answering.refresh();
      await started(reads, 1);

      events.dispatchEvent(event());
      reads[0]?.("bob");
      await running;
      const landed = answering.getSnapshot();
      events.dispatchEvent(event());

      expect([landed, answering.getSnapshot()]).toEqual([
        { status: "ready", value: "bob" },
        { status: "ready", value: "bob" },
      ]);
    },
  );

  test.for([{ when: "while it runs" }, { when: "after it failed" }])(
    "shows signed out when the read that started after signOut() asked fails, told $when",
    async ({ when }, { events }) => {
      const failures: Array<() => void> = [];
      const answering = createStore<Answer>(
        {
          loading: { status: "loading", value: null },
          read: () => {
            return new Promise<Answer>((_resolve, reject) => {
              failures.push(() => {
                reject(new Error("unreachable"));
              });
            });
          },
          failed: (previous) => {
            return { status: "error", value: previous.value };
          },
          signedOut: () => {
            return { status: "ready", value: null };
          },
        },
        { config: () => PROJECT, events },
      );
      const running = answering.refresh();
      await vi.waitFor(() => {
        expect(failures).toHaveLength(1);
      });

      if (when === "while it runs") {
        events.dispatchEvent(noSession(0));
      }
      failures[0]?.();
      await running;
      if (when === "after it failed") {
        events.dispatchEvent(noSession(0));
      }

      expect(answering.getSnapshot()).toEqual({ status: "ready", value: null });
    },
  );

  test.for(["zitadel-signout", ZITADEL_SESSION_CHANGED_EVENT, ZITADEL_SESSION_STALE_EVENT])(
    "reads nothing on %s when its definition opts out",
    async (type, { releasable, reads, events }) => {
      const unsubscribe = releasable.subscribe(() => {});
      await started(reads, 1);
      reads[0]?.("alice");
      await releasable.settled();

      events.dispatchEvent(new Event(type));
      const refreshed = releasable.refresh();
      await started(reads, 2);
      reads[1]?.("bob");
      await refreshed;
      unsubscribe();

      expect(reads).toHaveLength(2);
    },
  );
});
