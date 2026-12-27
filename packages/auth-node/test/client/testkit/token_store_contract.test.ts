import { ZitadelMemoryTokenStore } from "../../../src/client/store.ts";
import { tokenStoreContract } from "../../../src/client/testkit/index.ts";

describe("MemoryTokenStore", () => {
  it.each(tokenStoreContract(() => new ZitadelMemoryTokenStore()))("$name", async ({ run }) => {
    await expect(run()).resolves.toBeUndefined();
  });

  it("finds a store that gives a value twice", async () => {
    const store = new ZitadelMemoryTokenStore();
    const twice = {
      get: (key: string) => store.get(key),
      put: (key: string, value: string, life: number) => store.put(key, value, life),
      take: (key: string) => store.get(key),
    };
    const [, once] = tokenStoreContract(() => twice);
    await expect(once?.run()).rejects.toThrow("successful takes");
  });
});
