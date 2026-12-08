import { describe, expect, it, vi } from "vitest";

import { platformOperationName, withPlatformAccounts } from "@/api/platform-accounts";

describe("platformOperationName", () => {
  it("puts Platform after the verb, or after My", () => {
    expect(platformOperationName("createUser")).toBe("createPlatformUser");
    expect(platformOperationName("queryTeams")).toBe("queryPlatformTeams");
    expect(platformOperationName("getMyUser")).toBe("getMyPlatformUser");
    expect(platformOperationName("getMySessionCsrfToken")).toBe("getMyPlatformSessionCsrfToken");
  });
});

describe("withPlatformAccounts", () => {
  const api = {
    queryUsers: vi.fn((project: string, body: unknown) => ({ project, body })),
    queryPlatformUsers: vi.fn((body: unknown) => ({ platform: true, body })),
    listOrigins: vi.fn((project: string) => ({ project })),
  };
  const wrapped = withPlatformAccounts(api, () => "proj_platform");

  it("sends a call for the platform project to the platform's operation", () => {
    expect(wrapped.queryUsers("proj_platform", { page_size: 1 })).toEqual({
      platform: true,
      body: { page_size: 1 },
    });
  });

  it("leaves any other project's call, and operations without a twin, alone", () => {
    expect(wrapped.queryUsers("proj_1", {})).toEqual({ project: "proj_1", body: {} });
    expect(wrapped.listOrigins("proj_platform")).toEqual({ project: "proj_platform" });
  });

  it("leaves every call alone when the console signs in to an ordinary project", () => {
    const ordinary = withPlatformAccounts(api, () => undefined);
    expect(ordinary.queryUsers("proj_platform", {})).toEqual({
      project: "proj_platform",
      body: {},
    });
  });
});
