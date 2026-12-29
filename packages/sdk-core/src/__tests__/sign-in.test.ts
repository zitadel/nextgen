import { describe, expect, it } from "vitest";

import { signIn, type ZitadelSignInOptions } from "../session.js";

const LOCAL_PATHS: [string, string, string][] = [
  [
    "a path with a query and a fragment",
    "/admin/users?tab=roles#top",
    "/admin/users?tab=roles#top",
  ],
  ["the root", "/", "/"],
];

const DOT_SEGMENT_PATHS: [string, string, string][] = [
  ["a parent segment that stays a path", "/a/../dashboard", "/dashboard"],
];

const HOSTILE_PATHS: [string, string][] = [
  ["a protocol-relative URL", "//evil.example"],
  ["a backslash after the slash", "/\\evil.example"],
  ["a tab between the slashes", "/\t/evil.example"],
  ["a dot segment that collapses to two slashes", "/.//evil.example"],
  ["an absolute URL on another origin", "https://evil.example/dashboard"],
];

/**
 * Sign-in options that are refused, as `[name, options]`.
 */
const REFUSED_OPTIONS: [string, ZitadelSignInOptions][] = [
  ["an account name of 255 characters", { accountName: "a".repeat(255) }],
  ["an account name with a line feed", { accountName: "ada\n@example.com" }],
  ["an account name with a NUL", { accountName: "ada\u0000" }],
  ["a team id of 129 characters", { teamId: "t".repeat(129) }],
];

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

  onPage("leaves a next parameter of its own out of redirectTo", ({ location }) => {
    signIn({ redirectTo: "/reports?a=1&next=%2Fold" });

    expect(new URL(location.href).searchParams.get("next")).toBe("/reports?a=1");
  });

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

describe("signIn() options", () => {
  onPage("puts the account name, the purpose and the team on the login page", ({ location }) => {
    signIn({ accountName: "ada@example.com", flowPurpose: "register", teamId: "team-1" });

    expect(location.href).toBe(
      "https://app.example.com/login?account_name=ada%40example.com&flow_purpose=register&team_id=team-1",
    );
  });

  onPage("puts the options next to next and the query of loginPath", ({ location }) => {
    signIn({
      loginPath: "/login?theme=dark",
      redirectTo: "/reports",
      flowPurpose: "recovery",
    });

    expect(location.href).toBe(
      "https://app.example.com/login?theme=dark&flow_purpose=recovery&next=%2Freports",
    );
  });

  onPage("adds nothing for an omitted or empty option", ({ location }) => {
    signIn({ accountName: "", flowPurpose: undefined, teamId: "" });

    expect(location.href).toBe("https://app.example.com/login");
  });

  onPage("accepts an account name of 254 characters", ({ location }) => {
    signIn({ accountName: "a".repeat(254) });

    expect(new URL(location.href).searchParams.get("account_name")).toBe("a".repeat(254));
  });

  onPage.for(REFUSED_OPTIONS)("refuses %s and stays on the page", ([, options], { location }) => {
    expect(() => {
      signIn(options);
    }).toThrow(expect.objectContaining({ code: "E_ZITADEL_NAVIGATION_REFUSED" }));
    expect(location.href).toBe(PAGE);
  });

  onPage("never puts the account name in the error message", () => {
    expect(() => {
      signIn({ accountName: `secret-${"a".repeat(260)}` });
    }).toThrow(expect.objectContaining({ message: expect.not.stringContaining("secret") }));
  });
});
