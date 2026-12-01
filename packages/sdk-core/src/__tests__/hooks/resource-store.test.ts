import { describe, expect, it } from "vitest";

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

  it("forgets the read once the last listener leaves, so a later one reads again", async () => {
    const store = makeStore(readingFrom([item("a"), item("b")]));
    const unsubscribe = store.subscribe(() => {});
    await store.settled();
    unsubscribe();
    await flush();

    expect(store.getSnapshot()).toBe(initial);
    store.subscribe(() => {});
    await store.settled();

    expect(store.getSnapshot().value).toBe("b");
  });

  it("keeps the read when a listener leaves and comes straight back", async () => {
    const store = makeStore(readingFrom([item("a"), item("b")]));

    store.subscribe(() => {})();
    store.subscribe(() => {});
    await store.settled();
    await flush();

    expect(store.getSnapshot().value).toBe("a");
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
