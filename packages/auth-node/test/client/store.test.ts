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
});
