import { describe, expect, it, vi } from "vitest";

import { platformOperationName, withPlatformPaths } from "@/api/platform-paths";

describe("platformOperationName", () => {
  it("puts Platform after the verb, or after My", () => {
    expect(platformOperationName("createUser")).toBe("createPlatformUser");
    expect(platformOperationName("queryTeams")).toBe("queryPlatformTeams");
    expect(platformOperationName("getMyUser")).toBe("getMyPlatformUser");
    expect(platformOperationName("getMySessionCsrfToken")).toBe("getMyPlatformSessionCsrfToken");
  });

  it("stands in for Project: the platform is none of the projects", () => {
    expect(platformOperationName("getProject")).toBe("getPlatform");
    expect(platformOperationName("updateProject")).toBe("updatePlatform");
    expect(platformOperationName("listProjectMembers")).toBe("listPlatformMembers");
    expect(platformOperationName("addProjectOrigin")).toBe("addPlatformOrigin");
    expect(platformOperationName("listBranding")).toBe("listPlatformBranding");
    expect(platformOperationName("createFlow")).toBe("createPlatformFlow");
  });
});

describe("withPlatformPaths", () => {
  const api = {
    queryUsers: vi.fn((project: string, body: unknown) => ({ project, body })),
    queryPlatformUsers: vi.fn((body: unknown) => ({ platform: true, body })),
    listOrigins: vi.fn((project: string) => ({ project })),
    getProject: vi.fn((project: string) => ({ project })),
    getPlatform: vi.fn(() => ({ platform: true })),
  };
  const wrapped = withPlatformPaths(api, () => "proj_platform");

  it("sends a call for the platform project to the platform's operation", () => {
    expect(wrapped.queryUsers("proj_platform", { page_size: 1 })).toEqual({
      platform: true,
      body: { page_size: 1 },
    });
  });

  it("sends the platform project's own record to the platform's", () => {
    expect(wrapped.getProject("proj_platform")).toEqual({ platform: true });
    expect(wrapped.getProject("proj_1")).toEqual({ project: "proj_1" });
  });

  it("leaves any other project's call, and operations without a twin, alone", () => {
    expect(wrapped.queryUsers("proj_1", {})).toEqual({ project: "proj_1", body: {} });
    expect(wrapped.listOrigins("proj_platform")).toEqual({ project: "proj_platform" });
  });

  it("leaves every call alone when the console signs in to an ordinary project", () => {
    const ordinary = withPlatformPaths(api, () => undefined);
    expect(ordinary.queryUsers("proj_platform", {})).toEqual({
      project: "proj_platform",
      body: {},
    });
  });
});
