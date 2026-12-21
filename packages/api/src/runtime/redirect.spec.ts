import {
  DOT_SEGMENT_PATHS,
  HOSTILE_PATHS,
  LOCAL_PATHS,
} from "@zitadel/vitest-config/hostile-paths";
import { describe, expect, it } from "vitest";

import { isLocalPath, resolveLocalPath } from "./redirect.js";

const PAGE = "https://app.example.com/login?next=%2Fdashboard";

describe("isLocalPath", () => {
  it.each(LOCAL_PATHS)("accepts %s", (_name, value) => {
    expect(isLocalPath(value)).toBe(true);
  });

  it.each(HOSTILE_PATHS)("refuses %s", (_name, value) => {
    expect(isLocalPath(value)).toBe(false);
  });

  it.each(DOT_SEGMENT_PATHS)("refuses %s, since it judges the text alone", (_name, value) => {
    expect(isLocalPath(value)).toBe(false);
  });

  it.each(["/login?theme=dark", "/app/login", "/login?next=/a/../b", "/x#/./y"])(
    "ignores the query and the fragment of %s",
    (value) => {
      expect(isLocalPath(value)).toBe(true);
    },
  );
});

describe("resolveLocalPath", () => {
  it.each(LOCAL_PATHS)("returns the %s resolved", (_name, value, resolved) => {
    expect(resolveLocalPath(value, PAGE)).toBe(resolved);
  });

  it.each(DOT_SEGMENT_PATHS)("collapses %s", (_name, value, resolved) => {
    expect(resolveLocalPath(value, PAGE)).toBe(resolved);
  });

  it.each(HOSTILE_PATHS)("refuses %s", (_name, value) => {
    expect(resolveLocalPath(value, PAGE)).toBeUndefined();
  });

  it.each([
    ["null", null],
    ["undefined", undefined],
  ])("refuses %s", (_name, value) => {
    expect(resolveLocalPath(value, PAGE)).toBeUndefined();
  });

  it("refuses a base that is not a URL", () => {
    expect(resolveLocalPath("/dashboard", "not a url")).toBeUndefined();
  });

  it("takes a URL as the base", () => {
    expect(resolveLocalPath("/a/../b", new URL("http://localhost:3000/x"))).toBe("/b");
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
 * The characters that change how a URL parser reads a path.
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

describe("a value the check accepts", () => {
  it("never leaves the origin of the page it is resolved against", () => {
    const random = seeded(4189);
    let accepted = 0;
    for (let round = 0; round < 200_000; round += 1) {
      const length = 1 + Math.floor(random() * 9);
      let value = "";
      for (let part = 0; part < length; part += 1) {
        value += PARTS[Math.floor(random() * PARTS.length)];
      }
      for (const base of BASES) {
        const origin = new URL(base).origin;
        const resolved = resolveLocalPath(value, base);
        if (resolved !== undefined) {
          accepted += 1;
          const url = new URL(resolved, base);
          expect({ value, base, origin: url.origin }).toEqual({ value, base, origin });
          expect({ value, base, path: url.pathname.startsWith("//") }).toEqual({
            value,
            base,
            path: false,
          });
          expect({ value, base, again: resolveLocalPath(resolved, base) }).toEqual({
            value,
            base,
            again: resolved,
          });
        }
        if (isLocalPath(value)) {
          const url = new URL(value, base);
          expect({ value, base, origin: url.origin }).toEqual({ value, base, origin });
          expect({ value, base, path: url.pathname.startsWith("//") }).toEqual({
            value,
            base,
            path: false,
          });
          expect({ value, base, resolved: resolveLocalPath(value, base) }).not.toEqual({
            value,
            base,
            resolved: undefined,
          });
        }
      }
    }
    expect(accepted).toBeGreaterThan(1000);
  });
});
