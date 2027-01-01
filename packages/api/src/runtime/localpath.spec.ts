import { faker } from "@faker-js/faker";
import { describe, expect, it } from "vitest";

import { LocalPath } from "./localpath.js";

/**
 * Strings a browser can turn into a navigation to another host, or that name one outright. Every
 * place that decides whether a string is a local path must refuse every one, whether it judges
 * the text alone or resolves it against a real address.
 */
const HOSTILE_PATHS: [string, ...string[]][] = [
  ["a protocol-relative URL", "//evil.example"],
  ["a protocol-relative URL with a path", "//evil.example/dashboard"],
  ["a backslash after the slash", "/\\evil.example"],
  ["two leading backslashes", "\\\\evil.example"],
  ["a backslash further in", "/dashboard\\..\\..\\evil"],
  ["a tab between the slashes", "/\t/evil.example"],
  ["a line feed between the slashes", "/\n/evil.example"],
  ["a carriage return between the slashes", "/\r/evil.example"],
  ["a NUL", "/dashboard\u0000"],
  ["a unit separator", "/dashboard\u001f"],
  ["a DEL", "/dashboard\u007f"],
  ["a dot segment that collapses to two slashes", "/.//evil.example"],
  ["a parent segment that collapses to two slashes", "/a/..//evil.example"],
  ["a parent segment at the root", "/..//evil.example"],
  ["an encoded dot segment that collapses to two slashes", "/%2e//evil.example"],
  ["a mixed-case encoded parent segment", "/x/%2E%2e//evil.example"],
  ["a half-encoded parent segment", "/.%2e//evil.example"],
  ["an absolute URL on another origin", "https://evil.example/dashboard"],
  ["an absolute URL with userinfo", "https://user:pass@evil.example/"],
  ["userinfo without a scheme", "user@evil.example"],
  ["a javascript: URL", "javascript:alert(document.domain)"],
  ["a data: URL", "data:text/html,<script>alert(1)</script>"],
  ["a relative path", "dashboard"],
  ["a percent-encoded slash pair without a leading slash", "%2F%2Fevil.example"],
  ["a leading space", " /dashboard"],
  ["an empty string", ""],
];

/**
 * Paths that are local under both rules, as `[name, value, resolved]`: `resolved` is the path with
 * its query and fragment as a browser reads it.
 */
const LOCAL_PATHS: [string, ...string[]][] = [
  ["the root", "/", "/"],
  ["a path", "/dashboard", "/dashboard"],
  ["a trailing slash", "/login/", "/login/"],
  ["a query and a fragment", "/admin/users?tab=roles#top", "/admin/users?tab=roles#top"],
  ["an encoded slash pair", "/%2F%2Fevil.example", "/%2F%2Fevil.example"],
  ["a URL in the query", "/login?return=//evil.example", "/login?return=//evil.example"],
  ["a URL in the fragment", "/dashboard#//evil.example", "/dashboard#//evil.example"],
];

/**
 * Paths with a dot or empty segment that stays on the site. A value judged by its text alone, such
 * as a login path in the configuration, refuses them. A value resolved against a real address,
 * such as a `next` query parameter, accepts them as `[name, value, resolved]`.
 */
const DOT_SEGMENT_PATHS: [string, ...string[]][] = [
  ["a parent segment that stays a path", "/a/../dashboard", "/dashboard"],
  ["a dot segment", "/./dashboard", "/dashboard"],
  ["an encoded dot segment", "/%2e/dashboard", "/dashboard"],
  ["an empty segment", "/a//b", "/a//b"],
];

const PAGE = "https://app.example.com/login?next=%2Fdashboard";

describe("LocalPath.parse", () => {
  it.each(LOCAL_PATHS)("accepts %s", (_name, value) => {
    expect(LocalPath.parse(value)?.toString()).toBe(value);
  });

  it.each(HOSTILE_PATHS)("refuses %s", (_name, value) => {
    expect(LocalPath.parse(value)).toBeUndefined();
  });

  it.each(DOT_SEGMENT_PATHS)("refuses %s, since it judges the text alone", (_name, value) => {
    expect(LocalPath.parse(value)).toBeUndefined();
  });

  it.each(["/login?theme=dark", "/app/login", "/login?next=/a/../b", "/x#/./y"])(
    "ignores the query and the fragment of %s",
    (value) => {
      expect(LocalPath.parse(value)?.toString()).toBe(value);
    },
  );

  it.each([null, undefined])("refuses %s", (value) => {
    expect(LocalPath.parse(value)).toBeUndefined();
  });
});

describe("LocalPath.of", () => {
  it.each([...LOCAL_PATHS, ...DOT_SEGMENT_PATHS])("reads %s", (_name, value, resolved) => {
    expect(LocalPath.of(value, PAGE)?.toString()).toBe(resolved);
  });

  it.each(HOSTILE_PATHS)("refuses %s", (_name, value) => {
    expect(LocalPath.of(value, PAGE)).toBeUndefined();
  });

  it("refuses a base that is not a URL", () => {
    expect(LocalPath.of("/dashboard", "not a url")).toBeUndefined();
  });
});

describe("LocalPath.at", () => {
  it("reads the path of a URL on the base's origin", () => {
    expect(LocalPath.at(new URL("https://app.example.com/a?b=1#c"), PAGE)?.toString()).toBe(
      "/a?b=1#c",
    );
  });

  it("takes the origin of the address itself when it has no base", () => {
    expect(LocalPath.at("https://app.example.com/a?b=1")?.toString()).toBe("/a?b=1");
  });

  it.each([
    ["another origin", "https://evil.example/a"],
    ["another port", "https://app.example.com:8443/a"],
    ["another scheme", "http://app.example.com/a"],
    ["a doubled slash", "https://app.example.com//evil.example"],
  ])("refuses a URL on %s", (_name, value) => {
    expect(LocalPath.at(value, PAGE)).toBeUndefined();
  });

  it("refuses an address that is not a URL", () => {
    expect(LocalPath.at("not a url")).toBeUndefined();
  });

  it("reads the pathname without its query and fragment", () => {
    expect(LocalPath.parse("/login?a=1#b")?.pathname).toBe("/login");
  });
});

describe("LocalPath.next", () => {
  it.each([...LOCAL_PATHS, ...DOT_SEGMENT_PATHS])("reads %s", (_name, value, resolved) => {
    const page = `https://app.example.com/login?next=${encodeURIComponent(value)}`;

    expect(LocalPath.next(page)?.toString()).toBe(resolved);
  });

  it.each(HOSTILE_PATHS)("refuses %s", (_name, value) => {
    const page = `https://app.example.com/login?next=${encodeURIComponent(value)}`;

    expect(LocalPath.next(page)).toBeUndefined();
  });

  it.each([
    ["no next parameter", "https://app.example.com/login?sign_in=f1"],
    ["a page that is not a URL", "not a url"],
  ])("is undefined for %s", (_name, page) => {
    expect(LocalPath.next(page)).toBeUndefined();
  });
});

describe("LocalPath#withParams", () => {
  it("sets the parameters that have a value", () => {
    expect(
      LocalPath.parse("/login")
        ?.withParams({ purpose: "register", account_name: undefined, tab: "" })
        .toString(),
    ).toBe("/login?purpose=register");
  });

  it("keeps the query and the fragment of the path and replaces a parameter it has", () => {
    expect(
      LocalPath.parse("/login?theme=dark&purpose=login#top")
        ?.withParams({ purpose: "register" })
        .toString(),
    ).toBe("/login?theme=dark&purpose=register#top");
  });

  it("keeps the raw query text when no parameter has a value", () => {
    expect(LocalPath.parse("/login?sig=a%20b")?.withParams({ purpose: undefined }).toString()).toBe(
      "/login?sig=a%20b",
    );
  });

  it("leaves the path as it is when no parameter has a value", () => {
    expect(LocalPath.parse("/login#top")?.withParams({ purpose: undefined }).toString()).toBe(
      "/login#top",
    );
  });
});

describe("LocalPath#withNext", () => {
  const login = LocalPath.parse("/login");
  const reports = LocalPath.of("/reports?tab=open", PAGE);

  it("sets the next parameter to the path to return to", () => {
    expect(login?.withNext(reports).toString()).toBe("/login?next=%2Freports%3Ftab%3Dopen");
  });

  it("keeps the query and the fragment of the login path", () => {
    expect(LocalPath.parse("/login?theme=dark#top")?.withNext(reports).toString()).toBe(
      "/login?theme=dark&next=%2Freports%3Ftab%3Dopen#top",
    );
  });

  it("leaves the login path as it is without a path to return to", () => {
    expect(login?.withNext(undefined).toString()).toBe("/login");
  });

  it("leaves out a next parameter that the path to return to carries itself", () => {
    const page = LocalPath.of("/reports?a=1&next=%2Fold&b=2", PAGE);

    expect(login?.withNext(page).toString()).toBe("/login?next=%2Freports%3Fa%3D1%26b%3D2");
  });

  it("writes a next parameter that reads back as the same path", () => {
    const written = login?.withNext(reports).on(PAGE).href;

    expect(written && LocalPath.next(written)?.toString()).toBe("/reports?tab=open");
  });
});

describe("LocalPath#query", () => {
  it("reads the query parameters", () => {
    expect(LocalPath.parse("/login?sign_in=f1&a=2#x")?.query.get("sign_in")).toBe("f1");
  });

  it("is empty without a query", () => {
    expect(LocalPath.parse("/login")?.query.size).toBe(0);
  });
});

describe("LocalPath#isRoute", () => {
  it.each([
    ["/app", "/app/"],
    ["/app/", "/app"],
    ["/app?tab=1", "/app#top"],
    ["/", "/"],
  ])("sees %s and %s as the same page", (left, right) => {
    expect(LocalPath.parse(left)?.isRoute(LocalPath.parse(right) as LocalPath)).toBe(true);
  });

  it.each([
    ["/app", "/apps"],
    ["/app", "/app/x"],
    ["/", "/app"],
  ])("sees %s and %s as different pages", (left, right) => {
    expect(LocalPath.parse(left)?.isRoute(LocalPath.parse(right) as LocalPath)).toBe(false);
  });
});

describe("LocalPath#on", () => {
  it("puts the path on the origin of the base", () => {
    expect(LocalPath.parse("/login?a=1")?.on("http://localhost:3000/x").href).toBe(
      "http://localhost:3000/login?a=1",
    );
  });
});

/**
 * The characters and fragments that change how a URL parser reads a path.
 */
const PARTS = [
  "/",
  "/",
  "/",
  "\\",
  ".",
  "..",
  "%2e",
  "%2E",
  ".%2e",
  "%2f",
  "%5c",
  "?",
  "#",
  "@",
  ":",
  "\t",
  "\n",
  "\r",
  "\u0000",
  "\u001f",
  "\u007f",
  " ",
  "\uff0f",
  "\u2215",
  "a",
  "b",
  "evil.example",
  "https:",
  "javascript:",
  "%00",
  "%0a",
  "%09",
  "..;",
  "~",
];

const BASES = [
  "https://app.example.com/",
  "https://app.example.com/a/b/c?x=1#y",
  "http://localhost:3000/login",
  "https://app.example.com:8443/deep/er/page",
];

describe("a LocalPath built from any string", () => {
  // 200,000 rounds take about a second alone, and several times that on a CI runner that is also
  // running every other package's tests, so the default 5 seconds is too tight.
  it("never leaves the origin of the page it is put on", () => {
    faker.seed(4189);
    let built = 0;
    for (let round = 0; round < 200_000; round += 1) {
      const value = faker.helpers
        .multiple(() => faker.helpers.arrayElement(PARTS), { count: { min: 1, max: 9 } })
        .join("");
      for (const base of BASES) {
        const resolved = LocalPath.of(value, base);
        for (const path of [resolved, LocalPath.parse(value)]) {
          if (path === undefined) {
            continue;
          }
          built += 1;
          const url = path.on(base);
          expect({ value, base, origin: url.origin }).toEqual({
            value,
            base,
            origin: new URL(base).origin,
          });
          expect({ value, base, doubled: url.pathname.startsWith("//") }).toEqual({
            value,
            base,
            doubled: false,
          });
          if (path === resolved) {
            expect({ value, base, again: LocalPath.of(path.toString(), base)?.toString() }).toEqual(
              {
                value,
                base,
                again: path.toString(),
              },
            );
          }
        }
      }
    }
    expect(built).toBeGreaterThan(1000);
  }, 60_000);
});

describe("LocalPath#isRoute with many trailing slashes", () => {
  it("compares a long run of slashes in linear time", () => {
    const slashes = "/".repeat(200_000);

    expect(LocalPath.of(`/app${slashes}x`, PAGE)?.isRoute(LocalPath.parse("/app"))).toBe(false);
  });
});

describe("LocalPath with a lone surrogate", () => {
  it("is refused by parse and of instead of throwing", () => {
    expect(LocalPath.parse("/a\ud800")).toBeUndefined();
    expect(LocalPath.of("/a\ud800", PAGE)).toBeUndefined();
  });
});

describe("LocalPath#isRoute without a path", () => {
  it("is not the same page as no path", () => {
    expect(LocalPath.parse("/app")?.isRoute(undefined)).toBe(false);
  });

  it("compares below a base path", () => {
    expect(LocalPath.parse("/app/login")?.isRoute(LocalPath.parse("/login"), "/app")).toBe(true);
  });
});

describe("LocalPath without URL.canParse", () => {
  it("still reads addresses, as older browsers do", () => {
    const canParse = URL.canParse;
    Reflect.deleteProperty(URL, "canParse");
    try {
      expect(LocalPath.of("/a", "https://app.example.com")?.toString()).toBe("/a");
      expect(LocalPath.at("https://app.example.com/b")?.toString()).toBe("/b");
      expect(LocalPath.next("https://app.example.com/login?next=%2Fc")?.toString()).toBe("/c");
      expect(LocalPath.of("/a", "not a url")).toBeUndefined();
    } finally {
      URL.canParse = canParse;
    }
  });
});

describe("LocalPath.isRoute with an encoded base path", () => {
  it("strips a base path that holds a space", () => {
    const login = LocalPath.parse("/login");
    const page = LocalPath.at("https://app.example.com/mi%20app/login");

    expect(login?.isRoute(page, "/mi app")).toBe(true);
  });
});
