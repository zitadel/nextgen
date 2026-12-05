import { describe, expect, it } from "vitest";

import { sessionStore, type ZitadelSessionSnapshot } from "../../session.js";

/**
 * `it` in a runtime with a `window` and no `document`, as React Native has.
 */
const withoutDocument = it.extend<{ runtimeWindow: object }>({
  runtimeWindow: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
    async ({}, use) => {
      const runtimeWindow = {};
      Reflect.set(globalThis, "window", runtimeWindow);
      await use(runtimeWindow);
      Reflect.deleteProperty(globalThis, "window");
    },
    { auto: true },
  ],
});

describe("sessionStore() with a window and no document", () => {
  withoutDocument("answers settled() with loading instead of throwing", async () => {
    await expect(sessionStore().settled()).resolves.toMatchObject({ status: "loading" });
  });
});

describe("sessionStore() on a server", () => {
  it("hands a new subscriber the loading snapshot at once", () => {
    const seen: { first?: ZitadelSessionSnapshot } = {};

    const unsubscribe = sessionStore().subscribe((snapshot) => {
      seen.first ??= snapshot;
    });
    unsubscribe();

    expect(seen.first).toMatchObject({ status: "loading" });
  });
});
