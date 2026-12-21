import {
  DOT_SEGMENT_PATHS,
  HOSTILE_PATHS,
  LOCAL_PATHS,
} from "@zitadel/vitest-config/hostile-paths";
import { describe, expect, it } from "vitest";

import { sameOriginPath, signIn } from "../session.js";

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
    "round-trips %j through the next parameter",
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
      expect(next).toBe(path);
    },
  );

  onPage("sends no next parameter when redirectTo is empty", ({ location }) => {
    signIn({ redirectTo: "" });

    expect(location.href).toBe("https://app.example.com/login");
  });

  onPage.for(HOSTILE_PATHS.map(([, value]) => value).filter((value) => value !== ""))(
    "refuses the shared hostile redirectTo %j and stays on the page",
    (redirectTo, { location }) => {
      expect(() => {
        signIn({ redirectTo });
      }).toThrow(expect.objectContaining({ code: "E_ZITADEL_NAVIGATION_REFUSED" }));
      expect(location.href).toBe(PAGE);
    },
  );

  onPage.for(HOSTILE_PATHS.map(([, value]) => value).filter((value) => value !== ""))(
    "refuses the shared hostile loginPath %j and stays on the page",
    (loginPath, { location }) => {
      expect(() => {
        signIn({ loginPath });
      }).toThrow(expect.objectContaining({ code: "E_ZITADEL_NAVIGATION_REFUSED" }));
      expect(location.href).toBe(PAGE);
    },
  );

  onPage.for(DOT_SEGMENT_PATHS.map(([, value, resolved]) => ({ value, resolved })))(
    "collapses the dot segments of redirectTo %j",
    ({ value, resolved }, { location }) => {
      signIn({ redirectTo: value });

      expect(new URL(location.href).searchParams.get("next")).toBe(resolved);
    },
  );

  onPage.for(LOCAL_PATHS.map(([, value, resolved]) => ({ value, resolved })))(
    "sends the shared safe path %j through redirectTo",
    ({ value, resolved }, { location }) => {
      signIn({ redirectTo: value });

      expect(new URL(location.href).searchParams.get("next")).toBe(resolved);
    },
  );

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

describe("sameOriginPath()", () => {
  const origin = "https://app.example.com";

  it.each([
    ["a path with a query and a fragment", "/reports?tab=open#top", "/reports?tab=open#top"],
    ["a URL on the origin", "https://app.example.com/reports", "/reports"],
    ["a URL on another origin", "https://evil.example.com/reports", undefined],
    ["a path that starts with two slashes", "https://app.example.com//evil.com", undefined],
  ])("reads %s", (_name, value, expected) => {
    expect(sameOriginPath(new URL(value, origin), origin)).toBe(expected);
  });
});
