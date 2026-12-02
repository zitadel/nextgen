import { renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useUser } from "../index";

beforeEach(() => {});

afterEach(() => {});

describe("useUser()", () => {
  it("returns the same result object across re-renders while the answer is unchanged", () => {
    const project = { proxyPath: "/__nextgen", projectId: "t0-0" };
    const { result, rerender } = renderHook(() => useUser({ project }));

    const first = result.current;
    rerender();

    expect(result.current).toBe(first);
  });
});
