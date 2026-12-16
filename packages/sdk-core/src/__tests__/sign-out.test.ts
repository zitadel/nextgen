import { describe, expect, it } from "vitest";

import { signOut } from "../session.js";

/**
 * The page the tests stand on. Nothing in this file calls `configureZitadel()`, which is
 * write-once; `sign-out.configured.test.ts` holds every sign-out that runs with a project.
 */
const PAGE = "https://app.example.com/settings";

/**
 * `it` on a page: a `window` whose location is a plain object, and a `document`.
 */
const onPage = it.extend<{ location: { href: string } }>({
  location: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
    async ({}, use) => {
      const location = { href: PAGE };
      Reflect.set(globalThis, "window", { location });
      Reflect.set(globalThis, "document", Object.assign(new EventTarget(), { baseURI: PAGE }));
      await use(location);
      Reflect.deleteProperty(globalThis, "window");
      Reflect.deleteProperty(globalThis, "document");
    },
    { auto: true },
  ],
});

describe("signOut() before configureZitadel()", () => {
  onPage("rejects because no project is known, and stays on the page", async ({ location }) => {
    await expect(signOut({ redirectTo: "/bye" })).rejects.toMatchObject({
      code: "E_ZITADEL_SIGN_OUT_NO_PROJECT",
    });
    expect(location.href).toBe(PAGE);
  });

  onPage("does not need configureZitadel() when project is given", async () => {
    await expect(
      signOut({ project: { projectId: "p1", proxyPath: "http://127.0.0.1:1" } }),
    ).rejects.toMatchObject({ code: "E_ZITADEL_SIGN_OUT_FAILED" });
  });

  it("rejects without a browser", async () => {
    await expect(signOut()).rejects.toMatchObject({ code: "E_ZITADEL_NO_BROWSER" });
  });
});
