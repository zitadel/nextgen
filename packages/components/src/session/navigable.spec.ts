import { describe, expect, it } from "vitest";

import { isNavigable } from "./navigable.js";

const BASE = "https://app.test.invalid/account/";

describe("isNavigable", () => {
  it.each([
    ["an https URL", "https://other.test.invalid/after"],
    ["an http URL", "http://other.test.invalid/after"],
    ["a path", "/signed-out"],
    ["a relative URL", "bye"],
  ])("allows %s", (_label, target) => {
    expect(isNavigable(target, BASE)).toBe(true);
  });

  it.each([
    ["a javascript URL", "javascript:alert(1)"],
    ["a data URL", "data:text/html,hi"],
    ["a blob URL", "blob:https://app.test.invalid/id"],
  ])("refuses %s", (_label, target) => {
    expect(isNavigable(target, BASE)).toBe(false);
  });

  it("refuses a relative URL when the base is not a URL", () => {
    expect(isNavigable("/signed-out", "not a url")).toBe(false);
  });
});
