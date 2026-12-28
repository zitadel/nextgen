import { createServices, ZitadelMemoryCache, ZitadelMemoryLocker } from "../../src/port/port.ts";
import { diagnostics, observe } from "../../src/telemetry/channel.ts";

function setup(maxEntries = 10) {
  let time = 0;
  const cache = new ZitadelMemoryCache({ maxEntries, clock: { now: () => new Date(time) } });
  return { cache, advance: (seconds: number) => (time += seconds * 1000) };
}

const options = { leaseSeconds: 5, waitSeconds: 5 };

describe("MemoryCacheExpires", () => {
  it("expires an entry", async () => {
    const { cache, advance } = setup();
    await cache.put("a", "1", 10);
    expect(await cache.get("a")).toBe("1");
    advance(10);
    expect(await cache.get("a")).toBeUndefined();
  });
});

describe("MemoryCacheAddIfAbsent", () => {
  it("adds only if absent", async () => {
    const { cache, advance } = setup();
    expect(await cache.addIfAbsent("a", 10)).toBe(true);
    expect(await cache.addIfAbsent("a", 10)).toBe(false);
    advance(11);
    expect(await cache.addIfAbsent("a", 10)).toBe(true);
  });
});

describe("MemoryCacheRefusesWhenFull", () => {
  it("drops the oldest entry on put but fails closed on add", async () => {
    const { cache } = setup(1);
    await cache.put("a", "1", 10);
    await expect(cache.addIfAbsent("b", 10)).rejects.toMatchObject({ code: "store_unavailable" });
    await cache.put("b", "2", 10);
    expect(await cache.get("a")).toBeUndefined();
    expect(await cache.get("b")).toBe("2");
  });

  it("never evicts a marker to make room for a value", async () => {
    const { cache } = setup(1);
    await cache.addIfAbsent("used", 10);
    await expect(cache.put("b", "2", 10)).rejects.toMatchObject({ code: "store_unavailable" });
    expect(await cache.addIfAbsent("used", 10)).toBe(false);
  });

  it("frees expired entries before it refuses", async () => {
    const { cache, advance } = setup(1);
    await cache.addIfAbsent("a", 1);
    advance(2);
    expect(await cache.addIfAbsent("b", 1)).toBe(true);
  });

  it("honours cancellation and refuses a bad size", async () => {
    const { cache } = setup();
    await expect(cache.get("a", { signal: AbortSignal.abort() })).rejects.toThrow();
    expect(() => new ZitadelMemoryCache({ maxEntries: 0 })).toThrow("maxEntries");
  });
});

describe("MemoryCacheLimitsAnOwner", () => {
  const quota = { owner: "alice", limit: 2 };

  it("refuses a new key at the limit and still finds a used one", async () => {
    const { cache } = setup();
    expect(await cache.addWithinLimit("a", 10, quota)).toBe("added");
    expect(await cache.addWithinLimit("b", 10, quota)).toBe("added");
    expect(await cache.addWithinLimit("c", 10, quota)).toBe("over_limit");
    expect(await cache.addWithinLimit("a", 10, quota)).toBe("present");
  });

  it("does not limit another owner", async () => {
    const { cache } = setup();
    await cache.addWithinLimit("a", 10, { owner: "alice", limit: 1 });
    expect(await cache.addWithinLimit("b", 10, { owner: "bob", limit: 1 })).toBe("added");
  });

  it("frees room as keys expire", async () => {
    const { cache, advance } = setup();
    await cache.addWithinLimit("a", 1, quota);
    await cache.addWithinLimit("b", 5, quota);
    advance(1);
    expect(await cache.addWithinLimit("c", 10, quota)).toBe("added");
    expect(await cache.addWithinLimit("d", 10, quota)).toBe("over_limit");
    advance(4);
    expect(await cache.addWithinLimit("d", 10, quota)).toBe("added");
  });

  it("fails closed when the whole cache is full", async () => {
    const { cache } = setup(1);
    await cache.addWithinLimit("a", 10, quota);
    await expect(cache.addWithinLimit("b", 10, quota)).rejects.toMatchObject({
      code: "store_unavailable",
    });
  });
});

describe("MemoryLockerRunsOneAtATime", () => {
  it("runs one job at a time for a key", async () => {
    const locker = new ZitadelMemoryLocker();
    const order: string[] = [];
    const job = (name: string) => async () => {
      order.push(`start ${name}`);
      await new Promise((resolve) => setTimeout(resolve, 5));
      order.push(`end ${name}`);
    };
    await Promise.all([
      locker.withLock("k", job("a"), options),
      locker.withLock("k", job("b"), options),
    ]);
    expect(order).toEqual(["start a", "end a", "start b", "end b"]);
  });

  it("releases the lock when a job fails", async () => {
    const locker = new ZitadelMemoryLocker();
    const failing = locker.withLock("k", () => Promise.reject(new Error("boom")), options);
    await expect(failing).rejects.toThrow("boom");
    await expect(locker.withLock("k", async () => 1, options)).resolves.toBe(1);
  });

  it("runs fifty jobs of one key", async () => {
    const locker = new ZitadelMemoryLocker();
    let count = 0;
    await Promise.all(
      Array.from({ length: 50 }, () => locker.withLock("k", async () => ++count, options)),
    );
    expect(count).toBe(50);
  });
});

describe("MemoryLockerWaiterGivesUp", () => {
  it("gives try_again when the wait runs out", async () => {
    const locker = new ZitadelMemoryLocker();
    const gate = Promise.withResolvers<void>();
    const first = locker.withLock("k", () => gate.promise, options);
    await expect(
      locker.withLock("k", async () => 1, { leaseSeconds: 5, waitSeconds: 0.01 }),
    ).rejects.toMatchObject({ code: "try_again" });
    const later = locker.withLock("k", async () => 2, options);
    gate.resolve();
    await first;
    await expect(later).resolves.toBe(2);
  });

  it.each(["timeout", "cancel"])("keeps the lock after a waiter gives up on %s", async (how) => {
    const locker = new ZitadelMemoryLocker();
    const gate = Promise.withResolvers<void>();
    const first = locker.withLock("k", () => gate.promise, options);
    const controller = new AbortController();
    const quitter = locker.withLock("k", async () => 1, {
      leaseSeconds: 5,
      waitSeconds: how === "timeout" ? 0.01 : 5,
      signal: controller.signal,
    });
    if (how === "cancel") {
      controller.abort(new Error("gone"));
    }
    await expect(quitter).rejects.toThrow();
    let started = false;
    const later = locker.withLock("k", async () => (started = true), options);
    await new Promise((resolve) => setTimeout(resolve, 10));
    expect(started).toBe(false);
    gate.resolve();
    await first;
    await later;
    expect(started).toBe(true);
  });

  it("stops waiting when the caller cancels", async () => {
    const locker = new ZitadelMemoryLocker();
    const gate = Promise.withResolvers<void>();
    const first = locker.withLock("k", () => gate.promise, options);
    const controller = new AbortController();
    const second = locker.withLock("k", async () => 1, {
      ...options,
      signal: controller.signal,
    });
    controller.abort(new Error("gone"));
    await expect(second).rejects.toThrow("gone");
    gate.resolve();
    await first;
  });
});

describe("WithDefaults", () => {
  it("fills the defaults and freezes the result", () => {
    const services = createServices();
    expect(services.timeoutMs).toBe(10_000);
    expect(services.random).toBe(globalThis.crypto);
    expect(Object.isFrozen(services)).toBe(true);
  });

  it("keeps what was passed", () => {
    const fetch = vi.fn<typeof globalThis.fetch>();
    expect(createServices({ fetch, timeoutMs: 1 })).toMatchObject({ fetch, timeoutMs: 1 });
  });
});

describe("Observe", () => {
  // Node has no observer in the services: it publishes on diagnostics channels.
  it("runs the work unchanged when nothing listens", async () => {
    await expect(observe("zitadel.none", { a: 1 }, async (seen) => seen.a)).resolves.toBe(1);
  });

  it("publishes the operation to a listener", async () => {
    const channel = diagnostics()?.tracingChannel("zitadel.login.start");
    if (channel === undefined) {
      return;
    }
    let seen = 0;
    const handlers = {
      start: () => {
        seen += 1;
      },
    };
    channel.subscribe(handlers as never);
    await observe("zitadel.login.start", {}, async () => undefined);
    channel.unsubscribe(handlers as never);
    expect(seen).toBe(1);
  });
});
