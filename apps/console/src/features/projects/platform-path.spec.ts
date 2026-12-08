import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { _setRuntimeForTesting } from "@/runtime/runtime";

import { PLATFORM_PATH, platformPathRewrite } from "./platform-path";

const ORIGIN = "https://console.example";

function input(path: string): string | undefined {
  const url = platformPathRewrite.input?.({ url: new URL(path, ORIGIN) });
  return url instanceof URL ? `${url.pathname}${url.search}` : undefined;
}

function output(path: string): string | undefined {
  const url = platformPathRewrite.output?.({ url: new URL(path, ORIGIN) });
  return url instanceof URL ? `${url.pathname}${url.search}` : undefined;
}

describe("the platform's console paths", () => {
  beforeEach(() =>
    _setRuntimeForTesting({
      mode: "standalone",
      console_project_id: "proj_platform",
      platform_project_id: "proj_platform",
    }),
  );
  afterEach(() =>
    _setRuntimeForTesting({ mode: "standalone", console_project_id: "proj_platform" }),
  );

  it("is /platform", () => {
    expect(PLATFORM_PATH).toBe("/platform");
  });

  it.each([
    // The root has no Overview: its home is Projects.
    ["/platform", "/projects?project=proj_platform"],
    ["/platform/", "/projects?project=proj_platform"],
    ["/platform/users", "/users?project=proj_platform"],
    ["/platform/project/general", "/project/general?project=proj_platform"],
    ["/platform/users?status=active", "/users?status=active&project=proj_platform"],
    // The path says the platform, whatever the query names.
    ["/platform/users?project=proj_1", "/users?project=proj_platform"],
  ])("reads %s as %s", (external, internal) => {
    expect(input(external)).toBe(internal);
  });

  it.each(["/users", "/users?project=proj_1", "/platforms", "/platform-users", "/projects"])(
    "leaves %s to the router",
    (external) => {
      expect(input(external)).toBeUndefined();
    },
  );

  it.each([
    ["/?project=proj_platform", "/platform"],
    ["/users?project=proj_platform", "/platform/users"],
    ["/users?project=%22proj_platform%22", "/platform/users"],
    ["/teams?status=active&project=proj_platform", "/platform/teams?status=active"],
  ])("writes %s as %s", (internal, external) => {
    expect(output(internal)).toBe(external);
  });

  it.each(["/users?project=proj_1", "/projects", "/login"])("writes %s as it is", (internal) => {
    expect(output(internal)).toBeUndefined();
  });

  it("leaves every URL alone where there is no platform", () => {
    _setRuntimeForTesting({ mode: "standalone", console_project_id: "proj_1" });
    expect(input("/platform/users")).toBeUndefined();
    expect(output("/users?project=proj_1")).toBeUndefined();
  });
});
