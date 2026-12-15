import { describe, expect, it } from "vitest";

import { userStore, type ZitadelUserSnapshot } from "../../session.js";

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

describe("userStore() with a window and no document", () => {
  withoutDocument("answers settled() with loading instead of throwing", async () => {
    await expect(userStore().settled()).resolves.toMatchObject({ status: "loading" });
  });
});

describe("userStore() on a server", () => {
  it("hands a new subscriber the loading snapshot at once", () => {
    const seen: { first?: ZitadelUserSnapshot } = {};

    const unsubscribe = userStore().subscribe((snapshot) => {
      seen.first ??= snapshot;
    });
    unsubscribe();

    expect(seen.first).toMatchObject({ status: "loading" });
  });
});
