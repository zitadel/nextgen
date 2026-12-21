import {
  DOT_SEGMENT_PATHS,
  HOSTILE_PATHS,
  LOCAL_PATHS,
} from "@zitadel/vitest-config/hostile-paths";
import { describe, expect, it } from "vitest";

import { LocalPath } from "./localpath.js";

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
    ["no next parameter", "https://app.example.com/login?flow=f1"],
    ["a page that is not a URL", "not a url"],
  ])("is undefined for %s", (_name, page) => {
    expect(LocalPath.next(page)).toBeUndefined();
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
    expect(LocalPath.parse("/login?flow=f1&a=2#x")?.query.get("flow")).toBe("f1");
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
 * A seeded pseudo-random generator, so a failure reproduces.
 */
function seeded(seed: number): () => number {
  let state = seed;
  return () => {
    state = (state + 0x6d2b79f5) | 0;
    let mixed = Math.imul(state ^ (state >>> 15), 1 | state);
    mixed = (mixed + Math.imul(mixed ^ (mixed >>> 7), 61 | mixed)) ^ mixed;
    return ((mixed ^ (mixed >>> 14)) >>> 0) / 4294967296;
  };
}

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
  it("never leaves the origin of the page it is put on", () => {
    const random = seeded(4189);
    let built = 0;
    for (let round = 0; round < 200_000; round += 1) {
      const length = 1 + Math.floor(random() * 9);
      let value = "";
      for (let part = 0; part < length; part += 1) {
        value += PARTS[Math.floor(random() * PARTS.length)];
      }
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
