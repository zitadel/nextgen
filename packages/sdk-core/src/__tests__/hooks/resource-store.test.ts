import { afterEach, describe, expect, it, vi } from "vitest";

import { createResourceStore, type ResourceSnapshot } from "../../hooks/resource-store.js";

type Item = ResourceSnapshot & { value: string | null };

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

function makeStore(read: (previous: Item) => Promise<Item>) {
  return createResourceStore<Item>({
    initial,
    hasAnswer: (snapshot) => snapshot.value !== null,
    read,
  });
}

const flush = () => new Promise((resolve) => setTimeout(resolve, 0));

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
    await flush();

    expect(store.getSnapshot()).toEqual(item("a"));
    expect(heard).toEqual(["a"]);
  });

  it("serves the initial snapshot on the server", () => {
    const store = makeStore(readingFrom([item("a")]));
    expect(store.getServerSnapshot()).toBe(initial);
  });

  it("resolves an overtaken refresh with the newest read's snapshot", async () => {
    let answerFirst: (value: Item) => void = () => {};
    const store = makeStore(
      readingFrom([item("a"), new Promise((resolve) => (answerFirst = resolve)), item("b")]),
    );
    store.subscribe(() => {});
    await store.settled();

    const first = store.refresh();
    const second = store.refresh();
    await second;
    answerFirst(item("stale"));

    await expect(first).resolves.toEqual(item("b"));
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
    vi.useFakeTimers();
    const store = makeStore(readingFrom([item("a")]));
    const unsubscribe = store.subscribe(() => {});
    await store.settled();

    unsubscribe();
    await vi.advanceTimersByTimeAsync(999);

    expect(store.getSnapshot().value).toBe("a");
  });

  it("forgets the answer 1000 ms after the last listener leaves", async () => {
    vi.useFakeTimers();
    const store = makeStore(readingFrom([item("a")]));
    const unsubscribe = store.subscribe(() => {});
    await store.settled();

    unsubscribe();
    await vi.advanceTimersByTimeAsync(1000);

    expect(store.getSnapshot()).toBe(initial);
  });

  it("reads again for a listener that comes after the answer was forgotten", async () => {
    vi.useFakeTimers();
    const store = makeStore(readingFrom([item("a"), item("b")]));
    store.subscribe(() => {})();
    await vi.advanceTimersByTimeAsync(1000);

    store.subscribe(() => {});
    await store.settled();

    expect(store.getSnapshot().value).toBe("b");
  });

  it("keeps the answer without reading again for a listener that comes back within 1000 ms", async () => {
    vi.useFakeTimers();
    const store = makeStore(readingFrom([item("a"), item("b")]));
    const unsubscribe = store.subscribe(() => {});
    await store.settled();

    unsubscribe();
    await vi.advanceTimersByTimeAsync(500);
    store.subscribe(() => {});
    await vi.advanceTimersByTimeAsync(5000);

    expect(store.getSnapshot().value).toBe("a");
  });

  it("publishes a refresh without listeners and keeps its answer for 999 ms", async () => {
    vi.useFakeTimers();
    const store = makeStore(readingFrom([item("a")]));

    await store.refresh();
    await vi.advanceTimersByTimeAsync(999);

    expect(store.getSnapshot().value).toBe("a");
  });

  it("forgets the answer of a refresh without listeners after 1000 ms", async () => {
    vi.useFakeTimers();
    const store = makeStore(readingFrom([item("a")]));

    await store.refresh();
    await vi.advanceTimersByTimeAsync(1000);

    expect(store.getSnapshot()).toBe(initial);
  });

  it("drops an answer that arrives after the store forgot its read", async () => {
    vi.useFakeTimers();
    let answerLate: (value: Item) => void = () => {};
    const store = makeStore(readingFrom([new Promise((resolve) => (answerLate = resolve))]));
    store.subscribe(() => {})();
    await vi.advanceTimersByTimeAsync(1000);

    answerLate(item("late"));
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

  it("does not leave a rejected read unhandled, and still rejects for the caller", async () => {
    const store = makeStore(async () => {
      throw new Error("read failed");
    });

    await expect(store.settled()).rejects.toThrow("read failed");
    await flush();
  });
});
