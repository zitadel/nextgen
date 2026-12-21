import { describe, expect, it, vi } from "vitest";

import { refreshOn } from "./refresh-on.js";
import { Store } from "./store.js";

/**
 * Builds a store that answers "alice", then "bob", and refreshes when its tab dispatches `change`.
 *
 * @returns The store, the tab, and how many listeners the tab holds.
 */
function build() {
  const tab = new EventTarget();
  const answers = ["alice", "bob"].values();
  const store = new Store<string | undefined>(() => {
    return Promise.resolve(answers.next().value);
  });
  let listening = 0;
  refreshOn(store, (signal) => {
    tab.addEventListener("change", signal);
    listening += 1;
    return () => {
      tab.removeEventListener("change", signal);
      listening -= 1;
    };
  });
  return {
    store,
    tab,
    listeners: () => {
      return listening;
    },
  };
}

describe("refreshOn", () => {
  it("reads again when the signal arrives", async () => {
    const { store, tab } = build();
    const stop = store.snapshot.listen(() => {});
    await expect
      .poll(() => {
        return store.snapshot.value?.data;
      })
      .toBe("alice");

    tab.dispatchEvent(new Event("change"));

    await expect
      .poll(() => {
        return store.snapshot.value?.data;
      })
      .toBe("bob");
    stop();
  });

  it("listens only while the store has a subscriber", async () => {
    vi.useFakeTimers();
    try {
      const { store, listeners } = build();
      const before = listeners();

      const stop = store.snapshot.listen(() => {});
      const during = listeners();
      stop();
      await vi.advanceTimersByTimeAsync(1000);

      expect({
        before,
        during,
        after: listeners(),
      }).toEqual({
        before: 0,
        during: 1,
        after: 0,
      });
    } finally {
      vi.useRealTimers();
    }
  });
});
