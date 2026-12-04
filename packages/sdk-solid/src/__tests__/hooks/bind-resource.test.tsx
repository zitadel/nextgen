import { it } from "@zitadel/api-mock/vitest-browser";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import { createRoot } from "solid-js";
import { describe, expect, vi } from "vitest";

import { bindResource } from "../../hooks/bind-resource";

const PROJECT_ID = "solid-bind";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

interface View {
  keys: () => string[];
  refreshType: () => string;
  status: () => string;
  display: () => string | null | undefined;
  refresh: () => Promise<unknown>;
  unmount: () => void;
}

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

async function mount(): Promise<View> {
  const { result, dispose } = createRoot((dispose) => ({
    dispose,
    result: bindResource("useThing", sessionStore()),
  }));
  return {
    keys: () => Object.keys(result).sort(),
    refreshType: () => typeof result.refresh,
    status: () => result.status,
    display: () => result.session?.display,
    refresh: () => result.refresh(),
    unmount: () => dispose(),
  };
}

describe("bindResource()", () => {
  it("returns the fields of the bound store's snapshot and refresh, nothing else", async () => {
    const view = await mount();

    expect(view.keys()).toEqual(["error", "isRefreshing", "refresh", "session", "status"]);
    view.unmount();
  });

  it("returns the refresh of the store", async () => {
    const view = await mount();

    expect(view.refreshType()).toBe("function");
    view.unmount();
  });

  it("shows a change of the store after a refresh", async () => {
    applySession(null);
    await sessionStore().refresh();
    const view = await mount();
    await vi.waitFor(() => {
      expect(view.status()).toBe("unauthenticated");
    });

    applySession(SIGNED_IN);
    await sessionStore().refresh();
    await vi.waitFor(() => {
      expect(view.status()).toBe("authenticated");
    });

    expect(view.display()).toBe("Bob");
    view.unmount();
  });

  it("keeps the answer for a later remount", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    const first = await mount();
    first.unmount();
    applySession(null);
    vi.useFakeTimers();
    await vi.advanceTimersByTimeAsync(5000);
    vi.useRealTimers();

    const second = await mount();

    expect(second.status()).toBe("authenticated");
    second.unmount();
  });

  it("throws outside a component", () => {
    expect(() => {
      bindResource("useThing", sessionStore());
    }).toThrow(/useThing\(\)/);
  });

  it("shares a refresh with a component that mounts after another left", async () => {
    applySession(null);
    await sessionStore().refresh();
    const holder = createRoot((dispose) => {
      bindResource("useThing", sessionStore());
      return dispose;
    });
    holder();

    const after = createRoot((dispose) => {
      return {
        dispose,
        bound: bindResource("useThing", sessionStore()),
      };
    });
    applySession(SIGNED_IN);
    await sessionStore().refresh();

    await vi.waitFor(() => {
      expect(after.bound.status).toBe("authenticated");
    });
    after.dispose();
  });

  it("shares a refresh with a component that stays after another leaves", async () => {
    applySession(null);
    await sessionStore().refresh();
    const holder = createRoot((dispose) => {
      bindResource("useThing", sessionStore());
      return dispose;
    });
    const late = createRoot((dispose) => {
      return {
        dispose,
        bound: bindResource("useThing", sessionStore()),
      };
    });
    holder();
    await vi.waitFor(() => {
      expect(late.bound.status).toBe("unauthenticated");
    });

    applySession(SIGNED_IN);
    await sessionStore().refresh();
    await vi.waitFor(() => {
      expect(late.bound.status).toBe("authenticated");
    });
    late.dispose();
  });
});
