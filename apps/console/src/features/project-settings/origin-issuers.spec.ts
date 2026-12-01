import { describe, expect, it } from "vitest";

import { readOriginIssuers } from "@/features/project-settings/api";
import { _setRuntimeForTesting } from "@/runtime/runtime";

describe("readOriginIssuers", () => {
  it("gives the platform project no per-origin issuers", async () => {
    _setRuntimeForTesting({
      mode: "standalone",
      console_project_id: "proj_platform",
      platform_project_id: "proj_platform",
    });
    expect(await readOriginIssuers("proj_platform", Promise.resolve(undefined))).toBe("platform");
  });

  it("says unreadable when the live deployment cannot be read", async () => {
    expect(await readOriginIssuers("proj_1", Promise.reject(new Error("down")))).toBe("unreadable");
  });
});
