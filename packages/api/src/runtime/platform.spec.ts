import { describe, expect, it } from "vitest";

import { PLATFORM_PROJECT_ID, platformPath } from "./platform";

describe("platformPath", () => {
  it("puts the platform project's path on the platform's own", () => {
    expect(platformPath(`/projects/${PLATFORM_PROJECT_ID}`)).toBe("/platform");
    expect(platformPath(`/projects/${PLATFORM_PROJECT_ID}/users/query`)).toBe(
      "/platform/users/query",
    );
    expect(platformPath(`/projects/${PLATFORM_PROJECT_ID}/users/me?fields=id`)).toBe(
      "/platform/users/me?fields=id",
    );
  });

  it("leaves every other path as it is", () => {
    expect(platformPath("/projects/proj_acme/users/query")).toBe("/projects/proj_acme/users/query");
    expect(platformPath(`/projects/${PLATFORM_PROJECT_ID}x/users`)).toBe(
      `/projects/${PLATFORM_PROJECT_ID}x/users`,
    );
    expect(platformPath("/platform/search")).toBe("/platform/search");
  });
});
