import { ZitadelMemoryTokenStore } from "../../src/client/store.ts";
import { ZitadelFixedClock } from "../../src/testkit/index.ts";

describe("MemoryTokenStore", () => {
  it("gives a value once and not after its life", async () => {
    const clock = new ZitadelFixedClock();
    const store = new ZitadelMemoryTokenStore({ clock });
    await store.put("a", "1", 10);
    await expect(store.take("a")).resolves.toBe("1");
    await expect(store.take("a")).resolves.toBeUndefined();
    await store.put("b", "2", 10);
    clock.advance(10);
    await expect(store.get("b")).resolves.toBeUndefined();
  });

  async function filled(): Promise<ZitadelMemoryTokenStore> {
    const store = new ZitadelMemoryTokenStore();
    await store.put("other", "1", 60, { owner: "bob" });
    for (let i = 0; i < 100; i++) {
      await store.put(`k${i}`, "1", 60, { owner: "ada" });
    }
    return store;
  }

  it("drops the oldest record of a user at the limit of the user", async () => {
    const store = await filled();
    await store.put("k100", "1", 60, { owner: "ada" });
    await expect(store.get("k0")).resolves.toBeUndefined();
    await expect(store.get("k1")).resolves.toBe("1");
    await expect(store.get("other")).resolves.toBe("1");
  });

  it("drops nothing when a record is written again", async () => {
    const store = await filled();
    await store.put("k99", "2", 60, { owner: "ada" });
    await expect(store.get("k0")).resolves.toBe("1");
  });

  it("frees the place of a taken record", async () => {
    const store = await filled();
    await store.take("k50");
    await store.put("k100", "1", 60, { owner: "ada" });
    await expect(store.get("k0")).resolves.toBe("1");
  });

  it("drops the oldest record at the total limit", async () => {
    const store = new ZitadelMemoryTokenStore();
    for (let i = 0; i <= 100_000; i++) {
      await store.put(`k${i}`, "1", 60);
    }
    await expect(store.get("k0")).resolves.toBeUndefined();
    await expect(store.get("k1")).resolves.toBe("1");
  });
});
