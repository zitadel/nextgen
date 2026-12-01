import { renderHook } from "@testing-library/react";
import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { _resetSessionStoresForTesting } from "@zitadel/sdk-core/session";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useUser } from "../index";

beforeEach(() => {
  _resetConfigForTesting();
  _resetSessionStoresForTesting();
});

afterEach(() => {
  _resetConfigForTesting();
});

describe("useUser()", () => {
  it("returns the same result object across re-renders while the answer is unchanged", () => {
    const project = configureZitadel({ projectId: "proj-1" });
    const { result, rerender } = renderHook(() => useUser({ project }));

    const first = result.current;
    rerender();

    expect(result.current).toBe(first);
  });
});
