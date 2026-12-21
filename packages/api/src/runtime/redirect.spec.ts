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
