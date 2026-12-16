import { safeReturnPath } from "@zitadel/api/runtime/return-path";
import { describe, expect, it } from "vitest";

import { signIn } from "../session.js";

/**
 * The page the tests stand on.
 */
const PAGE = "https://app.example.com/pricing";

/**
 * `it` on a page: a `window` whose location is a plain object, so an assignment to `href` is read
 * back instead of navigating, and a `document` with the page as its base URL.
 */
const onPage = it.extend<{ location: { href: string } }>({
  location: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
    async ({}, use) => {
      const location = { href: PAGE };
      Reflect.set(globalThis, "window", { location });
      Reflect.set(globalThis, "document", { baseURI: PAGE });
      await use(location);
      Reflect.deleteProperty(globalThis, "window");
      Reflect.deleteProperty(globalThis, "document");
    },
    { auto: true },
  ],
});

describe("signIn()", () => {
  onPage("goes to /login without options", ({ location }) => {
    signIn();

    expect(location.href).toBe("https://app.example.com/login");
  });

  onPage("goes to loginPath when one is given", ({ location }) => {
    signIn({ loginPath: "/auth/sign-in" });

    expect(location.href).toBe("https://app.example.com/auth/sign-in");
  });

  onPage("puts redirectTo in the next parameter", ({ location }) => {
    signIn({ redirectTo: "/reports?tab=open" });

    expect(location.href).toBe("https://app.example.com/login?next=%2Freports%3Ftab%3Dopen");
  });

  onPage("goes to /login when loginPath is empty", ({ location }) => {
    signIn({ loginPath: "" });

    expect(location.href).toBe("https://app.example.com/login");
  });

  onPage("keeps the query loginPath has of its own", ({ location }) => {
    signIn({ loginPath: "/login?theme=dark", redirectTo: "/reports" });

    expect(location.href).toBe("https://app.example.com/login?theme=dark&next=%2Freports");
  });

  it.each(["/", "/reports", "/reports?tab=open&page=2", "/admin/users?tab=roles#top"])(
    "round-trips %j with the return path the login page reads",
    (path) => {
      const location = { href: PAGE };
      Reflect.set(globalThis, "window", { location });
      Reflect.set(globalThis, "document", { baseURI: PAGE });
      try {
        signIn({ redirectTo: path });
      } finally {
        Reflect.deleteProperty(globalThis, "window");
        Reflect.deleteProperty(globalThis, "document");
      }

      const next = new URL(location.href).searchParams.get("next");
      expect(safeReturnPath(next, location.href)).toBe(path);
    },
  );

  onPage("sends no next parameter when redirectTo is empty", ({ location }) => {
    signIn({ redirectTo: "" });

    expect(location.href).toBe("https://app.example.com/login");
  });

  onPage.for([
    "reports",
    "//evil.example",
    "/\\evil.example",
    "https://evil.example/",
    "https://app.example.com/reports",
    "javascript:alert(1)",
  ])("refuses redirectTo %j and stays on the page", (redirectTo, { location }) => {
    expect(() => {
      signIn({ redirectTo });
    }).toThrow(expect.objectContaining({ code: "E_ZITADEL_NAVIGATION_REFUSED" }));
    expect(location.href).toBe(PAGE);
  });

  onPage.for([
    "javascript:alert(1)",
    "data:text/html,hello",
    "http://[",
    "//evil.example/login",
    "https://evil.example/login",
  ])("refuses loginPath %j and stays on the page", (loginPath, { location }) => {
    expect(() => {
      signIn({ loginPath });
    }).toThrow(expect.objectContaining({ code: "E_ZITADEL_NAVIGATION_REFUSED" }));
    expect(location.href).toBe(PAGE);
  });

  it("throws without a browser", () => {
    expect(() => {
      signIn();
    }).toThrow(expect.objectContaining({ code: "E_ZITADEL_NO_BROWSER" }));
  });
});
