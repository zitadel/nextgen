import { ZitadelMemoryCache } from "../../src/port/port.ts";
import { ZitadelReplayGuard } from "../../src/proof/replay.ts";

describe("ReplayGuard", () => {
  it("accepts a value once for each kind", async () => {
    const guard = new ZitadelReplayGuard(new ZitadelMemoryCache());
    await expect(guard.first("a", "v", 60)).resolves.toBe(true);
    await expect(guard.first("a", "v", 60)).resolves.toBe(false);
    await expect(guard.first("b", "v", 60)).resolves.toBe(true);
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
