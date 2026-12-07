import { describe, expect, it } from "vitest";

import { defineResource } from "./define.js";

describe("defineResource", () => {
  it("reads every store it has built again on refreshCached", async () => {
    let reads = 0;
    const factory = defineResource(async (params: { id: string }) => {
      reads += 1;
      return params.id;
    });
    factory({ id: "a" });
    factory({ id: "b" });
    await factory.refreshCached();
    expect(reads).toBe(2);
  });

  it("shares one store for parameters whose keys are in a different order", () => {
    const factory = defineResource(async (params: { a: number; b: number }) => params.a + params.b);
    expect(factory({ a: 1, b: 2 })).toBe(factory({ b: 2, a: 1 }));
  });

  it("builds nothing on refreshCached before a store exists", async () => {
    let reads = 0;
    const factory = defineResource(async () => {
      reads += 1;
      return null;
    });
    await factory.refreshCached();
    expect(reads).toBe(0);
  });
});
