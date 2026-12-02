import { act, renderHook, waitFor } from "@testing-library/react";
import { applySession } from "@zitadel/api-mock";
import { _resetSessionStoresForTesting, sessionStore } from "@zitadel/sdk-core/session";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useBindResource } from "../hooks/bind-resource";

const BOB = {
  project_id: "proj-1",
  user_id: "user-1",
  user: {
    user_id: "user-1",
    identifier: "bob@example.com",
    display: "Bob",
  },
};

beforeEach(() => {
  _resetSessionStoresForTesting();
});

afterEach(() => {
  applySession(null);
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

  it("shows a change of the store after a refresh", async () => {
    applySession(null);
    const { result } = renderHook(() => {
      return useBindResource("useThing", sessionStore, { projectId: "proj-1" });
    });
    await waitFor(() => expect(result.current.status).toBe("unauthenticated"));

    applySession(BOB);
    await act(async () => {
      await result.current.refresh();
    });

    expect(result.current.status).toBe("authenticated");
    expect(result.current.session?.display).toBe("Bob");
  });

  it("keeps the answer for a remount made within one second", async () => {
    applySession(BOB);
    const first = renderHook(() => {
      return useBindResource("useThing", sessionStore, { projectId: "proj-1" });
    });
    await waitFor(() => expect(first.result.current.status).toBe("authenticated"));
    first.unmount();

    const second = renderHook(() => {
      return useBindResource("useThing", sessionStore, { projectId: "proj-1" });
    });

    expect(second.result.current.status).toBe("authenticated");
  });

  it("starts from the loading snapshot before the first read", () => {
    const seen: string[] = [];
    renderHook(() => {
      const bound = useBindResource("useThing", sessionStore, { projectId: "proj-1" });
      seen.push(bound.status);
      return bound;
    });

    expect(seen[0]).toBe("loading");
  });

  it("throws outside a component", () => {
    expect(() => {
      useBindResource("useThing", sessionStore, { projectId: "proj-1" });
    }).toThrow(/useThing\(\)/);
  });
});
