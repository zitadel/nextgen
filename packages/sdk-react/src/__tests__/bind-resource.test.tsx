import { renderHook } from "@testing-library/react";
import { _resetSessionStoresForTesting, sessionStore } from "@zitadel/sdk-core/session";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useBindResource } from "../hooks/bind-resource";

beforeEach(() => {
  _resetSessionStoresForTesting();
});

afterEach(() => {
  _resetSessionStoresForTesting();
});

describe("useBindResource()", () => {
  it("returns the fields of the bound store's snapshot and refresh, nothing else", () => {
    const { result } = renderHook(() => {
      return useBindResource("useThing", sessionStore, { projectId: "proj-1" });
    });

    expect(Object.keys(result.current).sort()).toEqual([
      "error",
      "isRefreshing",
      "refresh",
      "session",
      "status",
    ]);
  });

  it("returns the refresh of the store it looked up for the options", () => {
    const { result } = renderHook(() => {
      return useBindResource("useThing", sessionStore, { projectId: "proj-1" });
    });

    expect(result.current.refresh).toBe(sessionStore({ projectId: "proj-1" }).refresh);
  });
});
