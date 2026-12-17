import { describe, expect, it } from "vitest";

import { Store } from "./store.js";

describe("Store", () => {
  it("shows what the fetch answered", async () => {
    const store = new Store({ fetch: () => Promise.resolve("alice") });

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
    const store = new Store<string>({ fetch: () => Promise.reject(error) });

    await store.settled();

    expect(store.snapshot.value).toMatchObject({ status: "failed", data: undefined, error });
  });

  it("tells nobody when a quiet read finds the same data", async () => {
    const store = new Store({ fetch: () => Promise.resolve("alice") });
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
    const store = new Store<string>({ fetch: () => Promise.reject(new Error("offline")) });
    await store.settled();
    const failed = store.snapshot.value;
    const heard: unknown[] = [];
    const stop = store.snapshot.listen((snapshot) => {
      heard.push(snapshot);
    });

    await store.load();
    stop();

    expect({ same: store.snapshot.value === failed, heard }).toEqual({ same: true, heard: [] });
  });

  it("keeps the data when a later read fails", async () => {
    const answers = [Promise.resolve("alice"), Promise.reject(new Error("offline"))].values();
    const store = new Store<string>({ fetch: () => answers.next().value ?? Promise.resolve("") });
    await store.settled();

    await store.refresh();

    expect(store.snapshot.value).toMatchObject({ status: "failed", data: "alice" });
  });

  it("joins a read that is already running", async () => {
    const reads: number[] = [];
    const store = new Store({ fetch: () => Promise.resolve(reads.push(1)) });

    await Promise.all([store.load(), store.load()]);

    expect(reads).toHaveLength(1);
  });

  it("reads nothing once it has an answer", async () => {
    const reads: number[] = [];
    const store = new Store({ fetch: () => Promise.resolve(reads.push(1)) });
    await store.settled();

    await store.settled();

    expect(reads).toHaveLength(1);
  });

  it("marks the answer as refreshing while it reads again", async () => {
    const store = new Store({ fetch: () => Promise.resolve("alice") });
    await store.settled();

    const refreshing = store.refresh();

    expect(store.snapshot.value?.refreshing).toBe(true);
    await refreshing;
    expect(store.snapshot.value?.refreshing).toBe(false);
  });

  it("does not mark the answer as refreshing for a quiet load", async () => {
    const store = new Store({ fetch: () => Promise.resolve("alice") });
    await store.settled();

    const loading = store.load();

    expect(store.snapshot.value?.refreshing).toBe(false);
    await loading;
  });

  it("drops the answer of a read that a refresh replaced", async () => {
    const slow = new AbortController();
    const answers = [
      new Promise<string>((resolve) => {
        slow.signal.addEventListener("abort", () => {
          resolve("old");
        });
      }),
      Promise.resolve("new"),
    ].values();
    const store = new Store<string>({ fetch: () => answers.next().value ?? Promise.resolve("") });
    const first = store.load();
    await Promise.resolve();

    await store.refresh();
    slow.abort();
    await first;

    expect(store.snapshot.value?.data).toBe("new");
  });

  it("forgets the answer on reset", async () => {
    const store = new Store({ fetch: () => Promise.resolve("alice") });
    await store.settled();

    store.reset();

    expect(store.snapshot.value).toMatchObject({ status: "loading", data: undefined });
  });

  it("shows the result of a mutation without reading", async () => {
    const reads: number[] = [];
    const store = new Store<string>({
      fetch: () => {
        reads.push(1);
        return Promise.resolve("alice");
      },
    });

    await store.mutate(() => Promise.resolve(), { result: () => "bob" });

    expect({ data: store.snapshot.value?.data, reads }).toEqual({ data: "bob", reads: [] });
  });

  it("reads again after a mutation that knows no result", async () => {
    const answers = ["alice", "bob"].values();
    const store = new Store({ fetch: () => Promise.resolve(answers.next().value) });
    await store.settled();

    await store.mutate(() => Promise.resolve());

    await expect
      .poll(() => {
        return store.snapshot.value?.data;
      })
      .toBe("bob");
  });

  it("hands a mutation's messages to its plugins", async () => {
    const sent: string[] = [];
    const store = new Store<string, string>({
      fetch: () => Promise.resolve("alice"),
      plugins: [Store.broadcast({ listen: () => () => {}, send: (message) => sent.push(message) })],
    });

    await store.mutate(() => Promise.resolve(), { messages: ["changed"], result: () => "bob" });

    expect(sent).toEqual(["changed"]);
  });

  it("tells the plugins nothing when the mutation throws", async () => {
    const sent: string[] = [];
    const store = new Store<string, string>({
      fetch: () => Promise.resolve("alice"),
      plugins: [Store.broadcast({ listen: () => () => {}, send: (message) => sent.push(message) })],
    });

    await expect(
      store.mutate(() => Promise.reject(new Error("refused")), { messages: ["changed"] }),
    ).rejects.toThrow("refused");

    expect(sent).toEqual([]);
  });

  it("reads again when a plugin hears of a change", async () => {
    const tab = new EventTarget();
    const answers = ["alice", "bob"].values();
    const store = new Store<string | undefined, string>({
      fetch: () => Promise.resolve(answers.next().value),
      plugins: [
        Store.broadcast({
          listen: (listener) => {
            tab.addEventListener("change", listener);
            return () => {
              tab.removeEventListener("change", listener);
            };
          },
          send: () => {},
        }),
      ],
    });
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
});
