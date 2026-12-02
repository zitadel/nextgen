import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  createKeyedResource,
  createResourceStore,
  holdersOf,
  isBrowser,
  keepLastAnswer,
  type ResourceReadCause,
  type ResourceSnapshot,
} from "../../hooks/resource-store.js";

type Item = ResourceSnapshot & { value: string | null };

type Failable = ResourceSnapshot & { value: string | null; error: string | null };

const initial: Item = { value: null, isRefreshing: false };

function item(value: string): Item {
  return { value, isRefreshing: false };
}

function readingFrom(answers: (Item | Promise<Item>)[]): (previous: Item) => Promise<Item> {
  const remaining = [...answers];
  return async () => {
    const next = remaining.shift();
    if (next === undefined) {
      throw new Error("no answer left to read");
    }
    return next;
  };
}

function makeStore(read: (previous: Item, cause: ResourceReadCause) => Item | Promise<Item>) {
  return createResourceStore<Item>({
    initial,
    hasAnswer: (snapshot) => snapshot.value !== null,
    read,
  });
}

function followingThatThrows() {
  return createResourceStore<Item>({
    initial,
    hasAnswer: (snapshot) => snapshot.value !== null,
    read: () => item("read"),
    follow: () => {
      throw new Error("follow failed");
    },
  });
}

function deferred(): { promise: Promise<Item>; answer: (value: Item) => void } {
  let answer: (value: Item) => void = () => {};
  const promise = new Promise<Item>((resolve) => {
    answer = resolve;
  });
  return { promise, answer };
}

async function unhandledDuring(run: () => Promise<void>): Promise<unknown[]> {
  const reasons: unknown[] = [];
  const record = (reason: unknown) => {
    reasons.push(reason);
  };
  process.on("unhandledRejection", record);
  try {
    await run();
    await new Promise((resolve) => {
      setTimeout(resolve, 0);
    });
  } finally {
    process.off("unhandledRejection", record);
  }
  return reasons;
}

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
});

describe("createResourceStore()", () => {
  it("reads only once a listener subscribes, and publishes the answer", async () => {
    const store = makeStore(readingFrom([item("a"), item("b")]));

    expect(store.getSnapshot()).toBe(initial);

    const heard: (string | null)[] = [];
    store.subscribe(() => heard.push(store.getSnapshot().value));
    await store.settled();
    await vi.advanceTimersByTimeAsync(0);

    expect(store.getSnapshot()).toEqual(item("a"));
    expect(heard).toEqual(["a"]);
  });

  it("publishes a read that answers at once before subscribe() returns", () => {
    const store = makeStore(() => item("now"));

    store.subscribe(() => {});

    expect(store.getSnapshot()).toEqual(item("now"));
  });

  it("does not call a new listener before subscribe() returns", () => {
    const store = makeStore(() => item("now"));
    let calls = 0;

    store.subscribe(() => {
      calls++;
    });

    expect(calls).toBe(0);
  });

  it("calls a new listener once, a microtask after subscribe(), for a change it made", async () => {
    const store = makeStore(() => item("now"));
    let calls = 0;
    store.subscribe(() => {
      calls++;
    });

    await Promise.resolve();

    expect(calls).toBe(1);
  });

  it("tells the read whether it starts the store or refreshes it", async () => {
    const causes: ResourceReadCause[] = [];
    const store = makeStore(async (_previous, cause) => {
      causes.push(cause);
      return item(cause);
    });
    store.subscribe(() => {});
    await store.settled();

    await store.refresh();

    expect(causes).toEqual(["first", "refresh"]);
  });

  it("tells the read it refreshes when refresh() starts a store without an answer", async () => {
    const causes: ResourceReadCause[] = [];
    const store = makeStore(async (_previous, cause) => {
      causes.push(cause);
      return item(cause);
    });

    await store.refresh();

    expect(causes).toEqual(["refresh"]);
  });

  it("serves the initial snapshot on the server", () => {
    const store = makeStore(readingFrom([item("a")]));
    expect(store.getServerSnapshot()).toBe(initial);
  });

  it("resolves an overtaken refresh with the newest read's snapshot", async () => {
    const first = deferred();
    const store = makeStore(readingFrom([item("a"), first.promise, item("b")]));
    store.subscribe(() => {});
    await store.settled();

    const overtaken = store.refresh();
    const newest = store.refresh();
    await newest;
    first.answer(item("stale"));

    await expect(overtaken).resolves.toEqual(item("b"));
    expect(store.getSnapshot().value).toBe("b");
  });

  it("flags isRefreshing while a refresh runs over an answer", async () => {
    const store = makeStore(readingFrom([item("a"), item("a")]));
    store.subscribe(() => {});
    await store.settled();

    const refreshing = store.refresh();

    expect(store.getSnapshot().isRefreshing).toBe(true);
    await refreshing;
    expect(store.getSnapshot().isRefreshing).toBe(false);
  });

  it("stops calling a listener once it unsubscribes, and keeps calling the others", async () => {
    const store = makeStore(readingFrom([item("a"), item("b")]));
    const left: (string | null)[] = [];
    const stayed: (string | null)[] = [];
    const unsubscribe = store.subscribe(() => left.push(store.getSnapshot().value));
    store.subscribe(() => stayed.push(store.getSnapshot().value));
    await store.settled();

    unsubscribe();
    await store.refresh();

    expect(left).toEqual(["a"]);
    expect(stayed).toEqual(["a", "a", "b"]);
  });

  it("calls a function subscribed twice once per subscription", async () => {
    const store = makeStore(readingFrom([item("a")]));
    const heard: (string | null)[] = [];
    const listener = () => heard.push(store.getSnapshot().value);
    store.subscribe(listener);
    store.subscribe(listener);
    await store.settled();

    expect(heard).toEqual(["a", "a"]);
  });

  it("keeps calling a function subscribed twice after one of its subscriptions ends", async () => {
    const store = makeStore(readingFrom([item("a"), item("b")]));
    const heard: (string | null)[] = [];
    const listener = () => heard.push(store.getSnapshot().value);
    const unsubscribe = store.subscribe(listener);
    store.subscribe(listener);
    await store.settled();

    unsubscribe();
    unsubscribe();
    await store.refresh();

    expect(heard).toEqual(["a", "a", "a", "b"]);
  });

  it("keeps the answer for 999 ms after the last listener leaves", async () => {
    const store = makeStore(readingFrom([item("a")]));
    const unsubscribe = store.subscribe(() => {});
    await store.settled();

    unsubscribe();
    await vi.advanceTimersByTimeAsync(999);

    expect(store.getSnapshot().value).toBe("a");
  });

  it("forgets the answer 1000 ms after the last listener leaves", async () => {
    const store = makeStore(readingFrom([item("a")]));
    const unsubscribe = store.subscribe(() => {});
    await store.settled();

    unsubscribe();
    await vi.advanceTimersByTimeAsync(1000);

    expect(store.getSnapshot()).toBe(initial);
  });

  it("keeps the answer for 1000 ms after the final leave of overlapping visits, not the first", async () => {
    const store = makeStore(readingFrom([item("a")]));
    const leaveFirst = store.subscribe(() => {});
    await store.settled();

    leaveFirst();
    await vi.advanceTimersByTimeAsync(600);
    const leaveSecond = store.subscribe(() => {});
    await vi.advanceTimersByTimeAsync(600);
    leaveSecond();
    await vi.advanceTimersByTimeAsync(999);

    expect(store.getSnapshot().value).toBe("a");
  });

  it("forgets the answer 1000 ms after the final leave of overlapping visits", async () => {
    const store = makeStore(readingFrom([item("a")]));
    const leaveFirst = store.subscribe(() => {});
    await store.settled();

    leaveFirst();
    await vi.advanceTimersByTimeAsync(600);
    const leaveSecond = store.subscribe(() => {});
    await vi.advanceTimersByTimeAsync(600);
    leaveSecond();
    await vi.advanceTimersByTimeAsync(1000);

    expect(store.getSnapshot()).toBe(initial);
  });

  it("keeps one timer at a time, however often listeners leave and come back", () => {
    const store = makeStore(readingFrom([item("a")]));
    store.subscribe(() => {})();
    store.subscribe(() => {})();
    store.subscribe(() => {})();

    expect(vi.getTimerCount()).toBe(1);
  });

  it("reads again for a listener that comes after the answer was forgotten", async () => {
    const store = makeStore(readingFrom([item("a"), item("b")]));
    store.subscribe(() => {})();
    await vi.advanceTimersByTimeAsync(1000);

    store.subscribe(() => {});
    await store.settled();

    expect(store.getSnapshot().value).toBe("b");
  });

  it("keeps the answer without reading again for a listener that comes back within 1000 ms", async () => {
    const store = makeStore(readingFrom([item("a"), item("b")]));
    const unsubscribe = store.subscribe(() => {});
    await store.settled();

    unsubscribe();
    await vi.advanceTimersByTimeAsync(500);
    store.subscribe(() => {});
    await vi.advanceTimersByTimeAsync(5000);

    expect(store.getSnapshot().value).toBe("a");
  });

  it("reads again for the next listener when it may not retain the answer", async () => {
    const store = createResourceStore<Item>({
      initial,
      hasAnswer: (snapshot) => snapshot.value !== null,
      retains: (snapshot) => snapshot.value !== "a",
      read: readingFrom([item("a"), item("b")]),
    });
    store.subscribe(() => {});
    await store.settled();

    store.subscribe(() => {});
    await vi.advanceTimersByTimeAsync(0);

    expect(store.getSnapshot().value).toBe("b");
  });

  it("starts one read for two subscribers that come to an answer it may not retain", async () => {
    const slow = deferred();
    const answers = readingFrom([item("a"), slow.promise]);
    let reads = 0;
    const store = createResourceStore<Item>({
      initial,
      hasAnswer: (snapshot) => snapshot.value !== null,
      retains: (snapshot) => snapshot.value !== "a",
      read: (previous) => {
        reads++;
        return answers(previous);
      },
    });
    store.subscribe(() => {});
    await vi.advanceTimersByTimeAsync(0);

    store.subscribe(() => {});
    store.subscribe(() => {});

    expect(reads).toBe(2);
  });

  it("publishes a refresh without listeners and keeps its answer for 999 ms", async () => {
    const store = makeStore(readingFrom([item("a")]));

    await store.refresh();
    await vi.advanceTimersByTimeAsync(999);

    expect(store.getSnapshot().value).toBe("a");
  });

  it("forgets the answer of a refresh without listeners after 1000 ms", async () => {
    const store = makeStore(readingFrom([item("a")]));

    await store.refresh();
    await vi.advanceTimersByTimeAsync(1000);

    expect(store.getSnapshot()).toBe(initial);
  });

  it("holds the store while a refresh reads, so the clear timer of an earlier leave cannot reset it", async () => {
    const slow = deferred();
    const store = makeStore(readingFrom([item("a"), slow.promise]));
    store.subscribe(() => {})();
    await vi.advanceTimersByTimeAsync(500);

    const refreshing = store.refresh();
    await vi.advanceTimersByTimeAsync(2000);
    slow.answer(item("b"));

    await expect(refreshing).resolves.toEqual(item("b"));
    expect(store.getSnapshot()).toEqual(item("b"));
  });

  it("starts the clear timer when a refresh without listeners finishes, not when it starts", async () => {
    const slow = deferred();
    const store = makeStore(readingFrom([slow.promise]));
    const refreshing = store.refresh();
    await vi.advanceTimersByTimeAsync(1500);
    slow.answer(item("a"));
    await refreshing;

    await vi.advanceTimersByTimeAsync(999);

    expect(store.getSnapshot().value).toBe("a");
  });

  it("holds the store while settled() waits without listeners", async () => {
    const slow = deferred();
    const store = makeStore(readingFrom([slow.promise]));
    const settling = store.settled();
    await vi.advanceTimersByTimeAsync(1500);
    slow.answer(item("a"));

    await expect(settling).resolves.toEqual(item("a"));
  });

  it("drops an answer that arrives after the store forgot its read", async () => {
    const late = deferred();
    const store = makeStore(readingFrom([late.promise]));
    store.subscribe(() => {})();
    await vi.advanceTimersByTimeAsync(1000);

    late.answer(item("late"));
    await vi.advanceTimersByTimeAsync(0);

    expect(store.getSnapshot()).toBe(initial);
  });

  it("settled() resolves with the first snapshot that has an answer", async () => {
    const store = makeStore(readingFrom([item("a")]));
    await expect(store.settled()).resolves.toEqual(item("a"));
  });

  it("keeps the other listeners notified when one listener throws", async () => {
    const store = makeStore(readingFrom([item("a")]));
    const reached: string[] = [];
    store.subscribe(() => {
      throw new Error("listener failed");
    });
    store.subscribe(() => reached.push("other"));
    await store.settled();

    expect(reached).toEqual(["other"]);
  });

  it("leaves no unhandled rejection when a read used only through subscribe() rejects", async () => {
    vi.useRealTimers();
    const heard: Item[] = [];
    const store = makeStore(async () => {
      throw new Error("read failed");
    });

    const reasons = await unhandledDuring(async () => {
      store.subscribe(() => heard.push(store.getSnapshot()));
    });

    expect({ reasons, heard }).toEqual({ reasons: [], heard: [] });
  });

  it("resolves settled() with the current snapshot when a read rejects", async () => {
    const store = makeStore(async () => {
      throw new Error("read failed");
    });

    await expect(store.settled()).resolves.toEqual(initial);
  });

  it("resolves refresh() with the current snapshot when a read rejects", async () => {
    const store = makeStore(async () => {
      throw new Error("read failed");
    });

    await expect(store.refresh()).resolves.toEqual(initial);
  });

  it("keeps no rejected read as the latest when a read rejects", async () => {
    const store = makeStore(async () => {
      throw new Error("read failed");
    });
    await store.refresh();

    await expect(store.settled()).resolves.toEqual(initial);
  });

  it("leaves no unhandled rejection when a read throws before it returns a promise", async () => {
    vi.useRealTimers();
    const store = makeStore(() => {
      throw new Error("read threw");
    });

    const reasons = await unhandledDuring(async () => {
      store.subscribe(() => {});
    });

    expect(reasons).toEqual([]);
  });

  it("resolves refresh() when a read throws before it returns a promise", async () => {
    const store = makeStore(() => {
      throw new Error("read threw");
    });

    await expect(store.refresh()).resolves.toEqual(initial);
  });

  it("keeps no rejected read as the latest when a read throws before it returns a promise", async () => {
    const store = makeStore(() => {
      throw new Error("read threw");
    });
    store.subscribe(() => {});

    await expect(store.settled()).resolves.toEqual(initial);
  });

  it("publishes what it follows while active", () => {
    let send: (snapshot: Item) => void = () => {};
    const store = createResourceStore<Item>({
      initial,
      hasAnswer: (snapshot) => snapshot.value !== null,
      read: () => item("read"),
      follow: (publish) => {
        send = publish;
        return () => {
          send = () => {};
        };
      },
    });
    store.subscribe(() => {});

    send(item("followed"));

    expect(store.getSnapshot()).toEqual(item("followed"));
  });

  it("stops following when its last holder leaves, and follows again when a holder comes back", async () => {
    let following = 0;
    const store = createResourceStore<Item>({
      initial,
      hasAnswer: (snapshot) => snapshot.value !== null,
      read: () => item("read"),
      follow: () => {
        following += 1;
        return () => {
          following -= 1;
        };
      },
    });
    const unsubscribe = store.subscribe(() => {});
    await store.settled();
    unsubscribe();
    const seen = following;

    store.subscribe(() => {});

    expect({ afterLeaving: seen, afterComingBack: following }).toEqual({
      afterLeaving: 0,
      afterComingBack: 1,
    });
  });

  it("holds nothing after a subscribe whose follow throws", () => {
    const store = followingThatThrows();

    expect(() => store.subscribe(() => {})).toThrow("follow failed");
    expect(holdersOf(store)).toBe(0);
  });

  it("holds nothing after a refresh whose follow throws", async () => {
    const store = followingThatThrows();
    await store.refresh();

    expect(holdersOf(store)).toBe(0);
  });

  it("resolves refresh() with the current snapshot when follow throws", async () => {
    const store = followingThatThrows();

    await expect(store.refresh()).resolves.toEqual(initial);
  });

  it("resolves settled() with the current snapshot when follow throws", async () => {
    const store = followingThatThrows();

    await expect(store.settled()).resolves.toEqual(initial);
  });

  it("stops following when it forgets its answer", async () => {
    const following: boolean[] = [];
    const store = createResourceStore<Item>({
      initial,
      hasAnswer: (snapshot) => snapshot.value !== null,
      read: () => item("read"),
      follow: () => {
        following.push(true);
        return () => {
          following.push(false);
        };
      },
    });
    store.subscribe(() => {})();
    await vi.advanceTimersByTimeAsync(1000);

    expect(following).toEqual([true, false]);
  });
});

describe("createResourceStore() refreshes started by a subscriber", () => {
  it("resolves the first refresh with the newest answer when a subscriber starts a newer one", async () => {
    const pending: ((value: Item) => void)[] = [];
    const store = createResourceStore<Item>({
      initial,
      hasAnswer: (snapshot) => snapshot.value !== null,
      read: (previous) => {
        if (previous.value === null) {
          return item("first");
        }
        return new Promise<Item>((resolve) => {
          pending.push(resolve);
        });
      },
    });
    await store.settled();
    let newer: Promise<Item> | undefined;
    store.subscribe(() => {
      if (store.getSnapshot().isRefreshing && newer === undefined) {
        newer = store.refresh();
      }
    });

    const older = store.refresh();
    pending[0]?.(item("older"));
    pending[1]?.(item("newest"));

    await expect(older).resolves.toEqual(item("newest"));
    await expect(newer).resolves.toEqual(item("newest"));
  });
});

describe("createResourceStore() when a completed answer starts a newer refresh", () => {
  it("resolves the older refresh with the newer answer that a completion notification started", async () => {
    const pending: ((value: Item) => void)[] = [];
    const store = createResourceStore<Item>({
      initial,
      hasAnswer: (snapshot) => snapshot.value !== null,
      read: (previous) => {
        if (previous.value === null) {
          return item("first");
        }
        return new Promise<Item>((resolve) => {
          pending.push(resolve);
        });
      },
    });
    await store.settled();
    let newer: Promise<Item> | undefined;
    store.subscribe(() => {
      if (store.getSnapshot().value === "older" && newer === undefined) {
        newer = store.refresh();
      }
    });

    const older = store.refresh();
    pending[0]?.(item("older"));
    await vi.waitFor(() => {
      expect(newer).toBeDefined();
    });
    pending[1]?.(item("newest"));

    await expect(older).resolves.toEqual(item("newest"));
  });
});

describe("keepLastAnswer()", () => {
  const failure: Failable = { value: null, error: "boom", isRefreshing: false };

  it("keeps an answer worth keeping and reports the failure beside it", () => {
    const previous: Failable = { value: "a", error: null, isRefreshing: true };

    expect(keepLastAnswer(previous, (snapshot) => snapshot.value !== null, failure)).toEqual({
      value: "a",
      error: "boom",
      isRefreshing: false,
    });
  });

  it("returns the failure when there is no answer to keep", () => {
    const previous: Failable = { value: null, error: null, isRefreshing: false };

    expect(keepLastAnswer(previous, (snapshot) => snapshot.value !== null, failure)).toBe(failure);
  });
});

describe("createKeyedResource()", () => {
  it("returns the server store on a server", () => {
    const server = makeStore(() => item("server"));
    const keyed = createKeyedResource({ server, create: () => makeStore(() => item("browser")) });

    expect(keyed({ projectId: "proj-1" })).toBe(server);
  });
});

describe("isBrowser()", () => {
  it("is false where neither window nor document exists", () => {
    expect(isBrowser()).toBe(false);
  });
});
