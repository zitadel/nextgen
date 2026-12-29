import { afterEach, describe, expect, it } from "vitest";

import { returnPathFromLocation } from "./return-path.js";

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

describe("returnPathFromLocation", () => {
  afterEach(() => {
    history.replaceState(null, "", "/");
  });

  it.each([...LOCAL_PATHS, ...DOT_SEGMENT_PATHS])(
    "reads the shared local path for %s",
    (_name, value, resolved) => {
      history.replaceState(null, "", `/login?next=${encodeURIComponent(value)}`);

      expect(returnPathFromLocation()).toBe(resolved);
    },
  );

  it.each(HOSTILE_PATHS)("refuses the shared hostile value for %s", (_name, value) => {
    history.replaceState(null, "", `/login?next=${encodeURIComponent(value)}`);

    expect(returnPathFromLocation()).toBeUndefined();
  });

  it("reads the page's next query parameter", () => {
    history.replaceState(null, "", "/login?next=%2Fdashboard%3Ftab%3Droles");

    expect(returnPathFromLocation()).toBe("/dashboard?tab=roles");
  });

  it("refuses a next parameter that names another host", () => {
    history.replaceState(null, "", "/login?next=%2F%2Fevil.example");

    expect(returnPathFromLocation()).toBeUndefined();
  });

  it("is undefined when the page has no next parameter", () => {
    history.replaceState(null, "", "/login?sign_in=att_123");

    expect(returnPathFromLocation()).toBeUndefined();
  });
});
