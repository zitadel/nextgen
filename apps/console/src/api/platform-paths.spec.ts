import { afterEach, describe, expect, it, vi } from "vitest";

import * as runtime from "@/runtime/runtime";

import { onThePlatform } from "./platform-paths";

describe("onThePlatform", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("puts the platform project's requests on the platform's path", () => {
    vi.spyOn(runtime, "getPlatformProjectId").mockReturnValue("proj_platform");
    expect(onThePlatform("/api/v1/projects/proj_platform/users/query")).toBe(
      "/api/v1/platform/users/query",
    );
    expect(onThePlatform("https://x.test/api/v1/projects/proj_platform")).toBe(
      "https://x.test/api/v1/platform",
    );
    expect(onThePlatform("/api/v1/projects/proj_platform?fields=id")).toBe(
      "/api/v1/platform?fields=id",
    );
  });

  it("leaves every other request as it is", () => {
    vi.spyOn(runtime, "getPlatformProjectId").mockReturnValue("proj_platform");
    expect(onThePlatform("/api/v1/projects/proj_platformx/users")).toBe(
      "/api/v1/projects/proj_platformx/users",
    );
    expect(onThePlatform("/api/v1/projects/proj_acme/users")).toBe(
      "/api/v1/projects/proj_acme/users",
    );
  });

  it("changes nothing where the deployment has no platform project", () => {
    vi.spyOn(runtime, "getPlatformProjectId").mockReturnValue(undefined);
    expect(onThePlatform("/api/v1/projects/proj_platform/users")).toBe(
      "/api/v1/projects/proj_platform/users",
    );
  });
});
