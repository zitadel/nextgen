import { configureZitadel, getApi } from "@zitadel/api/config";
import { describe, expect, it } from "vitest";

import { useZitadelApi } from "../../runtime/composables/useZitadelApi";

describe("useZitadelApi composable", () => {
  // configureZitadel() is write-once for the page and cannot be cleared, so the no-project case
  // runs first, before the configured-project case below configures this file's project.
  it("throws a clear error when no project is configured", () => {
    expect(() => useZitadelApi()).toThrow(/no Zitadel project is configured/);
  });

  it("returns the API client of the configured project", () => {
    const project = configureZitadel({ projectId: "proj_test", proxyPath: "/__nextgen" });

    expect(useZitadelApi()).toBe(getApi(project));
  });
});
