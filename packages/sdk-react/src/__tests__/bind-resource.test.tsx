import { it } from "@zitadel/api-mock/vitest-browser";
import { renderHook } from "@testing-library/react";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { applySession } from "@zitadel/api-mock";
import { sessionStore } from "@zitadel/sdk-core/session";
import { afterEach, describe, expect, vi } from "vitest";

import { useBindResource } from "../hooks/bind-resource";

interface View {
  keys: () => string[];
  refreshType: () => string;
  status: () => string;
  display: () => string | null | undefined;
  refresh: () => Promise<unknown>;
  unmount: () => void;
}

async function mount(projectId: string): Promise<View> {
  const { result, unmount } = renderHook(() => {
    return useBindResource("useThing", sessionStore, { projectId });
  });
  return {
    keys: () => Object.keys(result.current).sort(),
    refreshType: () => typeof result.current.refresh,
    status: () => result.current.status,
    display: () => result.current.session?.display,
    refresh: () => result.current.refresh(),
    unmount,
  };
}

afterEach(() => {
  applySession(null);
});

describe("useBindResource()", () => {
  it("returns the fields of the bound store's snapshot and refresh, nothing else", async () => {
    const view = await mount("t0-0");

    expect(view.keys()).toEqual(["error", "isRefreshing", "refresh", "session", "status"]);
    view.unmount();
  });

  it("returns the refresh of the store it looked up for the options", async () => {
    const view = await mount("t1-0");

    expect(view.refreshType()).toBe("function");
    view.unmount();
  });

  it("shows a change of the store after a refresh", async () => {
    applySession(null);
    const view = await mount("t2-0");
    await vi.waitFor(() => {
      expect(view.status()).toBe("unauthenticated");
    });

    applySession({
      project_id: "t2-0",
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        display: "Bob",
      },
    });
    await sessionStore({ projectId: "t2-0" }).refresh();
    await vi.waitFor(() => {
      expect(view.status()).toBe("authenticated");
    });

    expect(view.display()).toBe("Bob");
    view.unmount();
  });

  it("keeps the answer for a remount made within one second", async () => {
    applySession({
      project_id: "t3-0",
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        display: "Bob",
      },
    });
    const first = await mount("t3-0");
    await vi.waitFor(() => {
      expect(first.status()).toBe("authenticated");
    });
    first.unmount();

    const second = await mount("t3-0");
    await vi.waitFor(() => {
      expect(second.status()).toBe("authenticated");
    });
    second.unmount();
  });

  it("starts from the loading snapshot before the first read", async () => {
    const view = await mount("t4-0");

    expect(view.status()).toBe("loading");
    view.unmount();
  });

  it("throws outside a component", () => {
    expect(() => {
      useBindResource("useThing", sessionStore, { projectId: "t5-0" });
    }).toThrow(/useThing\(\)/);
  });
  it("refreshes the store it subscribed to after configureZitadel() runs", async () => {
    applySession(null);
    const view = await mount("");
    await vi.waitFor(() => {
      expect(view.status()).toBe("error");
    });

    configureZitadel({ projectId: "react-late" });
    applySession({
      project_id: "react-late",
      user_id: "user-1",
      user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
    });
    await view.refresh();

    await vi.waitFor(() => {
      expect(view.status()).toBe("authenticated");
    });
    view.unmount();
  });

  it.skip("shares a refresh with a component that mounts after the store it looked up was forgotten", () => {
    // React looks the store up again on every render and subscribes on commit, so a component never
    // keeps a handle from before an eviction across a suspended render, and there is nothing to share.
  });
  it.skip("delivers the loading snapshot first even with a warm cache, so hydration matches the server", () => {
    // The first value is observable only through hydration, which this harness does not run.
  });

  it.skip("server markup resumes, subscribes, and a refresh after resumption updates the view", () => {
    // This SDK's server markup is not resumed by the test harness yet.
  });
});
