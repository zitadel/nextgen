import { describe, expect, it } from "vitest";

import { addonPagePath } from "./page-path";

describe("addonPagePath", () => {
  it("is the address once the router settles, also where only an ancestor matched", () => {
    expect(
      addonPagePath({
        status: "idle",
        location: { pathname: "/settings/nowhere" },
        matches: [{ pathname: "/" }],
      }),
    ).toBe("/settings/nowhere");
  });

  it("is the committed leaf's path while a navigation loads", () => {
    expect(
      addonPagePath({
        status: "pending",
        location: { pathname: "/users/u2" },
        matches: [{ pathname: "/" }, { pathname: "/users/u1" }],
      }),
    ).toBe("/users/u1");
  });

  it("drops the trailing slash an index route's match carries, keeping the root's", () => {
    const pending = (leaf: string) =>
      addonPagePath({
        status: "pending",
        location: { pathname: "/users" },
        matches: [{ pathname: leaf }],
      });
    expect(pending("/projects/")).toBe("/projects");
    expect(pending("/")).toBe("/");
  });

  it("keeps the address the leaf was resolved for, slash and all", () => {
    const pending = (shown: string, leaf: string) =>
      addonPagePath({
        status: "pending",
        location: { pathname: "/users" },
        resolvedLocation: { pathname: shown },
        matches: [{ pathname: leaf }],
      });
    expect(pending("/projects/", "/projects/")).toBe("/projects/");
    expect(pending("/projects", "/projects/")).toBe("/projects");
    // The matches can commit before `resolvedLocation` follows.
    expect(pending("/projects", "/users/u1")).toBe("/users/u1");
  });
});
