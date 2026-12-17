import { describe, expect, it, vi } from "vitest";

import { ZITADEL_SESSION_STALE_EVENT } from "@zitadel/api/config";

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

  test.for([
    { held: null, expected: 1 },
    { held: "alice", expected: 2 },
  ])(
    "has read $expected time(s) after zitadel-session-stale when it holds $held",
    async ({ held, expected }, { events }) => {
      const answered: Answer[] = [];
      const answering = createStore<Answer>(
        {
          loading: { status: "loading", value: null },
          read: async () => {
            const answer: Answer = { status: "ready", value: held };
            answered.push(answer);
            return answer;
          },
          failed: (previous) => previous,
          signedOut: (snapshot) => snapshot.value === null,
        },
        { config: () => PROJECT, events },
      );
      await answering.settled();

      events.dispatchEvent(new Event(ZITADEL_SESSION_STALE_EVENT));
      await answering.settled();

      expect(answered).toHaveLength(expected);
    },
  );

  test("reads again on zitadel-session-stale while a read runs over a signed-out answer", async ({
    events,
  }) => {
    const waiting: Array<(answer: Answer) => void> = [];
    const answering = createStore<Answer>(
      {
        loading: { status: "loading", value: null },
        read: () => {
          return new Promise<Answer>((resolve) => {
            waiting.push(resolve);
          });
        },
        failed: (previous) => previous,
        signedOut: (snapshot) => snapshot.value === null,
      },
      { config: () => PROJECT, events },
    );
    const first = answering.settled();
    await started(waiting, 1);
    waiting[0]?.({ status: "ready", value: null });
    await first;

    const refreshed = answering.refresh();
    await started(waiting, 2);
    events.dispatchEvent(new Event(ZITADEL_SESSION_STALE_EVENT));
    await started(waiting, 3);
    waiting[2]?.({ status: "ready", value: "bob" });

    expect(await refreshed).toEqual({ status: "ready", value: "bob" });
  });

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
