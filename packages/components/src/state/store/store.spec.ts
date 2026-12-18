import { describe, expect, it } from "vitest";

import { Store } from "./store.js";

/**
 * A promise that waits until the test answers or fails it.
 */
type Gate<T> = {
  promise: Promise<T>;
  open: (value: T) => void;
  fail: (error: Error) => void;
};

/**
 * Builds a promise that waits until the test lets it go.
 *
 * @returns The promise, and what answers it.
 */
function gate<T>(): Gate<T> {
  let open: (value: T) => void = () => {};
  let fail: (error: Error) => void = () => {};
  const promise = new Promise<T>((resolve, reject) => {
    open = resolve;
    fail = reject;
  });
  return {
    promise,
    open,
    fail,
  };
}

describe("Store", () => {
  it("shows what the fetch answered", async () => {
    const store = new Store(() => Promise.resolve("alice"));

    await store.settled();

    expect(store.snapshot.value).toEqual({
      status: "ready",
      data: "alice",
      error: undefined,
      refreshing: false,
    });
  });

  it("shows the error of a first read that failed", async () => {
    const error = new Error("offline");
    const store = new Store<string>(() => {
      return Promise.reject(error);
    });

    await store.settled();

    expect(store.snapshot.value).toMatchObject({
      status: "failed",
      data: undefined,
      error,
    });
  });

  it("shows the error of a fetch that throws before it returns a promise", async () => {
    const error = new Error("broken");
    const store = new Store<string>(() => {
      throw error;
    });

    await store.settled();

    expect(store.snapshot.value).toMatchObject({
      status: "failed",
      error,
    });
  });

  it("tells nobody when a quiet read finds the same data", async () => {
    const store = new Store(() => Promise.resolve("alice"));
    await store.settled();
    const heard: unknown[] = [];
    const stop = store.snapshot.listen((snapshot) => {
      heard.push(snapshot);
    });

    await store.load();
    stop();

    expect(heard).toEqual([]);
  });

  it("keeps the same snapshot when a first read fails again", async () => {
    const store = new Store<string>(() => {
      return Promise.reject(new Error("offline"));
    });
    await store.settled();
    const failed = store.snapshot.value;
    const heard: unknown[] = [];
    const stop = store.snapshot.listen((snapshot) => {
      heard.push(snapshot);
    });

    await store.load();
    stop();

    expect({
      same: store.snapshot.value === failed,
      heard,
    }).toEqual({
      same: true,
      heard: [],
    });
  });

  it("keeps the data when a later read fails", async () => {
    const answers = [Promise.resolve("alice"), Promise.reject(new Error("offline"))].values();
    const store = new Store<string>(() => {
      return answers.next().value ?? Promise.resolve("");
    });
    await store.settled();

    await store.refresh();

    expect(store.snapshot.value).toMatchObject({
      status: "failed",
      data: "alice",
    });
  });

  it("stops showing that it refreshes when the refresh of a failed first read fails", async () => {
    const store = new Store<string>(() => {
      return Promise.reject(new Error("offline"));
    });
    await store.settled();

    await store.refresh();

    expect(store.snapshot.value).toMatchObject({
      status: "failed",
      refreshing: false,
    });
  });

  it("reads again on settled after a first read that failed", async () => {
    const answers = [Promise.reject(new Error("offline")), Promise.resolve("alice")].values();
    const store = new Store<string>(() => {
      return answers.next().value ?? Promise.resolve("");
    });
    await store.settled();

    await store.settled();

    expect(store.snapshot.value).toMatchObject({
      status: "ready",
      data: "alice",
    });
  });

  it("joins a read that is already running", async () => {
    const reads: number[] = [];
    const store = new Store(() => {
      return Promise.resolve(reads.push(1));
    });

    await Promise.all([store.load(), store.load()]);

    expect(reads).toHaveLength(1);
  });

  it("reads nothing once it has an answer", async () => {
    const reads: number[] = [];
    const store = new Store(() => {
      return Promise.resolve(reads.push(1));
    });
    await store.settled();

    await store.settled();

    expect(reads).toHaveLength(1);
  });

  it("marks the answer as refreshing while it reads again", async () => {
    const store = new Store(() => Promise.resolve("alice"));
    await store.settled();

    const refreshing = store.refresh();

    expect(store.snapshot.value?.refreshing).toBe(true);
    await refreshing;
    expect(store.snapshot.value?.refreshing).toBe(false);
  });

  it("does not mark the answer as refreshing for a quiet load", async () => {
    const store = new Store(() => Promise.resolve("alice"));
    await store.settled();

    const loading = store.load();

    expect(store.snapshot.value?.refreshing).toBe(false);
    await loading;
  });

  it("does not mark a first read as refreshing", async () => {
    const first = gate<string>();
    const store = new Store(() => {
      return first.promise;
    });

    const refreshing = store.refresh();

    expect(store.snapshot.value).toMatchObject({
      status: "loading",
      refreshing: false,
    });
    first.open("alice");
    await refreshing;
  });

  it("drops the answer of a read that a refresh replaced", async () => {
    const slow = gate<string>();
    const answers = [slow.promise, Promise.resolve("new")].values();
    const store = new Store<string>(() => {
      return answers.next().value ?? Promise.resolve("");
    });
    const first = store.load();
    await Promise.resolve();

    await store.refresh();
    slow.open("old");
    await first;

    expect(store.snapshot.value?.data).toBe("new");
  });

  it("drops the failure of a read that a refresh replaced", async () => {
    const slow = gate<string>();
    const answers = [slow.promise, Promise.resolve("new")].values();
    const store = new Store<string>(() => {
      return answers.next().value ?? Promise.resolve("");
    });
    const first = store.load();
    await Promise.resolve();

    await store.refresh();
    slow.fail(new Error("late"));
    await first;

    expect(store.snapshot.value).toMatchObject({
      status: "ready",
      data: "new",
    });
  });

  it("resolves a refresh only once the read that replaced its own has finished", async () => {
    const second = gate<string>();
    const answers = [Promise.resolve("alice"), Promise.resolve("bob"), second.promise].values();
    const store = new Store<string>(() => {
      return answers.next().value ?? Promise.resolve("");
    });
    await store.settled();
    const first = store.refresh();

    void store.refresh();
    second.open("carol");
    await first;

    expect(store.snapshot.value?.data).toBe("carol");
  });

  it("lets a refresh go when its own read never answers and a newer read answers", async () => {
    const never = gate<string>();
    const answers = [never.promise, Promise.resolve("newer")].values();
    const store = new Store<string>(() => {
      return answers.next().value ?? Promise.resolve("");
    });
    const first = store.refresh();
    await Promise.resolve();

    await store.refresh();
    await first;

    expect(store.snapshot.value?.data).toBe("newer");
  });

  it("shows data without reading", () => {
    const reads: number[] = [];
    const store = new Store<string>(() => {
      reads.push(1);
      return Promise.resolve("alice");
    });

    store.show("bob");

    expect({
      data: store.snapshot.value?.data,
      reads,
    }).toEqual({
      data: "bob",
      reads: [],
    });
  });

  it("drops the answer of a read that is running when it shows data", async () => {
    const slow = gate<string>();
    const store = new Store<string>(() => {
      return slow.promise;
    });
    const loading = store.load();

    store.show("bob");
    slow.open("old");
    await loading;

    expect(store.snapshot.value?.data).toBe("bob");
  });

  it("forgets the answer on reset", async () => {
    const store = new Store(() => Promise.resolve("alice"));
    await store.settled();

    store.reset();

    expect(store.snapshot.value).toMatchObject({
      status: "loading",
      data: undefined,
    });
  });

  it("makes a new snapshot on reset, even while it is loading", () => {
    const store = new Store<string>(() => {
      return new Promise<string>(() => {});
    });
    const before = store.snapshot.value;

    store.reset();

    expect(store.snapshot.value).not.toBe(before);
  });

  it("makes one read when a refresh follows the first subscriber at once", async () => {
    const reads: number[] = [];
    const store = new Store(() => {
      return Promise.resolve(reads.push(1));
    });
    const stop = store.snapshot.listen(() => {});

    await store.refresh();
    stop();

    expect(reads).toHaveLength(1);
  });

  it("drops the answer of a read that is running when it resets", async () => {
    const slow = gate<string>();
    const store = new Store<string>(() => {
      return slow.promise;
    });
    const loading = store.load();

    store.reset();
    slow.open("old");
    await loading;

    expect(store.snapshot.value).toMatchObject({
      status: "loading",
      data: undefined,
    });
  });
});
