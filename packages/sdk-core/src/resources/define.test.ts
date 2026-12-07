import { ApiError } from "@zitadel/api/runtime/fetch";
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

describe("defineResource races", () => {
  it("keeps the newer answer when an older read resolves last", async () => {
    const pending: Array<(value: string) => void> = [];
    const factory = defineResource(
      () =>
        new Promise<string>((resolve) => {
          pending.push(resolve);
        }),
    );
    const store = factory();
    const older = store.refresh();
    const newer = store.refresh();
    const [resolveOlder, resolveNewer] = pending;
    if (!resolveOlder || !resolveNewer) {
      throw new Error("two reads were expected");
    }
    resolveNewer("newer");
    await newer;
    resolveOlder("older");
    await older;
    expect(store.get().data).toBe("newer");
  });
});

describe("defineResource failures", () => {
  it("drops the answer when the server says nobody is signed in", async () => {
    const answers: Array<() => Promise<string>> = [
      async () => "alice",
      async () => {
        throw new ApiError(401, "/users/me", null, "unauthenticated");
      },
    ];
    const factory = defineResource(() => answers.shift()?.() ?? Promise.resolve("none"));
    const store = factory();
    await store.refresh();
    await store.refresh();
    expect(store.get().data).toBeNull();
  });

  it("keeps the answer when a read fails for another reason", async () => {
    const answers: Array<() => Promise<string>> = [
      async () => "alice",
      async () => {
        throw new ApiError(503, "/users/me", null, "unavailable");
      },
    ];
    const factory = defineResource(() => answers.shift()?.() ?? Promise.resolve("none"));
    const store = factory();
    await store.refresh();
    await store.refresh();
    expect(store.get().data).toBe("alice");
  });
});

describe("defineResource replaced reads", () => {
  it("resolves a replaced refresh with the newest answer", async () => {
    const pending: Array<(value: string) => void> = [];
    const factory = defineResource(
      () =>
        new Promise<string>((resolve) => {
          pending.push(resolve);
        }),
    );
    const store = factory();
    const older = store.refresh();
    const newer = store.refresh();
    const [resolveOlder, resolveNewer] = pending;
    if (!resolveOlder || !resolveNewer) {
      throw new Error("two reads were expected");
    }
    resolveOlder("older");
    await new Promise<void>((settle) => {
      setTimeout(settle, 0);
    });
    resolveNewer("newer");
    await newer;
    expect((await older).data).toBe("newer");
  });
});
