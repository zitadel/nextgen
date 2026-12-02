import { getApi } from "@zitadel/api/config";
import { afterEach, describe, expect, it } from "vitest";

import { useZitadelApi } from "../../runtime/composables/useZitadelApi";

afterEach(() => {});

describe("useZitadelApi composable", () => {
  it("throws a clear error when no project is configured", () => {
    expect(() => useZitadelApi()).toThrow(/no Zitadel project is configured/);
  });
});
