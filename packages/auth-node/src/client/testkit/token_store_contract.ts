import type { ZitadelContractCase } from "../../testkit/contracts.ts";
import type { ZitadelTokenStore } from "../store.ts";

export function expectEqual(actual: unknown, expected: unknown, what: string): void {
  if (actual !== expected) {
    throw new Error(`${what}: expected ${String(expected)}, got ${String(actual)}`);
  }
}

/**
 * The rules of a token store. Each case gets a new store.
 *
 * @example
 * ```ts
 * for (const { name, run } of tokenStoreContract(() => new MyStore())) {
 *   it(name, run);
 * }
 * ```
 */
export function tokenStoreContract(
  create: () => ZitadelTokenStore | Promise<ZitadelTokenStore>,
): readonly ZitadelContractCase[] {
  // Keys differ between runs, for a store that keeps its values.
  const key = () => `zitadel:mcp:contract:${crypto.randomUUID()}`;
  return [
    {
      name: "gives the value that was put, and nothing for another key",
      async run() {
        const store = await create();
        const one = key();
        await store.put(one, "a", 60);
        await store.put(one, "b", 60);
        expectEqual(await store.get(one), "b", "get");
        expectEqual(await store.get(key()), undefined, "get of an unknown key");
      },
    },
    {
      name: "takes a value once, also for 1,000 parallel takes",
      async run() {
        const store = await create();
        const one = key();
        await store.put(one, "a", 60);
        const taken = await Promise.all(Array.from({ length: 1000 }, () => store.take(one)));
        expectEqual(taken.filter((value) => value !== undefined).length, 1, "successful takes");
        expectEqual(await store.get(one), undefined, "get after take");
      },
    },
    {
      name: "forgets a value after its life",
      async run() {
        const store = await create();
        const one = key();
        await store.put(one, "a", 1);
        await new Promise((resolve) => setTimeout(resolve, 1100));
        expectEqual(await store.get(one), undefined, "get after the life");
      },
    },
  ];
}
