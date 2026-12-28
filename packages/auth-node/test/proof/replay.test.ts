import { ZitadelMemoryCache } from "../../src/port/port.ts";
import { ZitadelReplayGuard } from "../../src/proof/replay.ts";

describe("ReplayGuard", () => {
  it("accepts a value once for each kind", async () => {
    const guard = new ZitadelReplayGuard(new ZitadelMemoryCache());
    await expect(guard.first("a", "v", 60)).resolves.toBe(true);
    await expect(guard.first("a", "v", 60)).resolves.toBe(false);
    await expect(guard.first("b", "v", 60)).resolves.toBe(true);
  });

  it("refuses a new value of an owner at the limit", async () => {
    const guard = new ZitadelReplayGuard(new ZitadelMemoryCache());
    const quota = { owner: "alice", limit: 1 };
    await expect(guard.first("jti", "a", 60, { quota })).resolves.toBe(true);
    await expect(guard.first("jti", "b", 60, { quota })).rejects.toMatchObject({
      code: "proof_limit_reached",
      httpStatus: 429,
    });
    await expect(guard.first("jti", "a", 60, { quota })).resolves.toBe(false);
  });

  it("fails closed on an answer that it does not know", async () => {
    const cache = new ZitadelMemoryCache();
    cache.addWithinLimit = () => Promise.resolve(true as never);
    const quota = { owner: "alice", limit: 1 };
    await expect(
      new ZitadelReplayGuard(cache).first("jti", "a", 60, { quota }),
    ).rejects.toMatchObject({ code: "store_unavailable" });
  });

  it("fails closed when the cache fails", async () => {
    const cache = new ZitadelMemoryCache();
    cache.addIfAbsent = () => Promise.reject(new Error("down"));
    await expect(new ZitadelReplayGuard(cache).first("a", "v", 60)).rejects.toMatchObject({
      code: "store_unavailable",
    });
  });

  it("fails closed when the cache is full", async () => {
    const guard = new ZitadelReplayGuard(new ZitadelMemoryCache({ maxEntries: 1 }));
    await expect(guard.first("jti", "a", 60)).resolves.toBe(true);
    await expect(guard.first("jti", "b", 60)).rejects.toMatchObject({ code: "store_unavailable" });
  });
});
