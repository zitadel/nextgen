import { describe, expect, it, vi } from "vitest";

import { createResourceStore, type ResourceSnapshot } from "../../hooks/resource-store.js";

type Item = ResourceSnapshot & { value: string | null };

const initial: Item = { value: null, isRefreshing: false };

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
    const read = vi.fn(async () => ({ value: "a", isRefreshing: false }));
    const store = makeStore(read);

    expect(store.getSnapshot()).toBe(initial);
    expect(read).not.toHaveBeenCalled();

    const listener = vi.fn();
    store.subscribe(listener);
    await flush();

    expect(store.getSnapshot()).toEqual({ value: "a", isRefreshing: false });
    expect(listener).toHaveBeenCalled();
    expect(read).toHaveBeenCalledTimes(1);
  });

  it("serves the initial snapshot on the server", () => {
    const store = makeStore(async () => ({ value: "a", isRefreshing: false }));
    expect(store.getServerSnapshot()).toBe(initial);
  });

  it("resolves an overtaken refresh with the newest read's snapshot", async () => {
    let answerFirst: (value: Item) => void = () => {};
    const read = vi
      .fn<(previous: Item) => Promise<Item>>()
      .mockResolvedValueOnce({ value: "a", isRefreshing: false })
      .mockReturnValueOnce(new Promise((resolve) => (answerFirst = resolve)))
      .mockResolvedValueOnce({ value: "b", isRefreshing: false });
    const store = makeStore(read);
    store.subscribe(() => {});
    await flush();

    const first = store.refresh();
    const second = store.refresh();
    await second;
    answerFirst({ value: "stale", isRefreshing: false });

    await expect(first).resolves.toEqual({ value: "b", isRefreshing: false });
    expect(store.getSnapshot().value).toBe("b");
  });

  it("flags isRefreshing while a refresh runs over an answer", async () => {
    const read = vi
      .fn<(previous: Item) => Promise<Item>>()
      .mockResolvedValueOnce({ value: "a", isRefreshing: false })
      .mockResolvedValueOnce({ value: "a", isRefreshing: false });
    const store = makeStore(read);
    store.subscribe(() => {});
    await flush();

    const refreshing = store.refresh();

    expect(store.getSnapshot().isRefreshing).toBe(true);
    await refreshing;
    expect(store.getSnapshot().isRefreshing).toBe(false);
  });

  it("forgets the read once the last listener leaves, so a later one reads again", async () => {
    const read = vi.fn(async () => ({ value: "a", isRefreshing: false }));
    const store = makeStore(read);
    const unsubscribe = store.subscribe(() => {});
    await flush();
    unsubscribe();
    await flush();

    expect(store.getSnapshot()).toBe(initial);
    store.subscribe(() => {});
    await flush();

    expect(read).toHaveBeenCalledTimes(2);
  });

  it("keeps the read when a listener leaves and comes straight back", async () => {
    const read = vi.fn(async () => ({ value: "a", isRefreshing: false }));
    const store = makeStore(read);

    store.subscribe(() => {})();
    store.subscribe(() => {});
    await flush();

    expect(read).toHaveBeenCalledTimes(1);
  });

  it("settled() resolves with the first snapshot that has an answer", async () => {
    const store = makeStore(async () => ({ value: "a", isRefreshing: false }));
    await expect(store.settled()).resolves.toEqual({ value: "a", isRefreshing: false });
  });

  it("keeps the other listeners notified when one listener throws", async () => {
    const store = makeStore(async () => ({ value: "a", isRefreshing: false }));
    const reached = vi.fn();
    store.subscribe(() => {
      throw new Error("listener failed");
    });
    store.subscribe(reached);
    await flush();

    expect(reached).toHaveBeenCalled();
  });

  it("does not leave a rejected read unhandled, and still rejects for the caller", async () => {
    const store = makeStore(async () => {
      throw new Error("read failed");
    });

    await expect(store.settled()).rejects.toThrow("read failed");
    await flush();
  });
});
