import { describe, expect, it, vi } from "vitest";

import { createStore, type ZitadelStore } from "../../hooks/store.js";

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
 * `it` with a store of the test's own whose reads wait for the test: each read that starts adds the
 * function that answers it to `reads`, in the order the reads started.
 */
const test = it.extend<{
  reads: Array<(value: string) => void>;
  store: ZitadelStore<Answer>;
}>({
  // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
  reads: async ({}, use) => {
    await use([]);
  },
  store: async ({ reads }, use) => {
    await use(
      createStore<Answer>(
        {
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
        },
        { config: () => PROJECT, events: new EventTarget() },
      ),
    );
  },
});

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
});
