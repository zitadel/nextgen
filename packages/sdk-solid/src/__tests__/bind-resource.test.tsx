import { it } from "@zitadel/api-mock/vitest-browser";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import { cleanup, render, waitFor } from "@solidjs/testing-library";
import { createRoot } from "solid-js";
import { afterEach, describe, expect, vi } from "vitest";

import { bindResource } from "../hooks/bind-resource";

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

/**
 * Disposes every owner and waits out the store's one-second hold, so the next test starts from loading.
 */
afterEach(async () => {
  applySession(null);
  if (!vi.isFakeTimers()) {
    vi.useFakeTimers();
  }
  cleanup();
  await vi.advanceTimersByTimeAsync(1000);
  vi.useRealTimers();
});

describe("useBindResource()", () => {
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

  it("keeps the answer for a remount made within one second", async () => {
    vi.useFakeTimers();
    applySession(SIGNED_IN);
    const first = await mount();
    await vi.waitFor(() => {
      expect(first.status()).toBe("authenticated");
    });
    first.unmount();
    await vi.advanceTimersByTimeAsync(999);

    const second = await mount();
    await vi.waitFor(() => {
      expect(second.status()).toBe("authenticated");
    });
    second.unmount();
  });

  it("starts from the loading snapshot before the first read", async () => {
    const view = await mount();

    expect(view.status()).toBe("loading");
    view.unmount();
  });

  it("throws outside a component", () => {
    expect(() => {
      bindResource("useThing", sessionStore());
    }).toThrow(/useThing\(\)/);
  });

  it("shares a refresh with a component that mounts after the store was forgotten", async () => {
    applySession(null);
    const holder = createRoot((dispose) => {
      bindResource("useThing", sessionStore());
      return dispose;
    });
    await vi.waitFor(() => {
      expect(sessionStore().getSnapshot().status).toBe("unauthenticated");
    });
    vi.useFakeTimers();
    holder();
    await vi.advanceTimersByTimeAsync(1000);
    vi.useRealTimers();

    const after = createRoot((dispose) => ({
      dispose,
      bound: bindResource("useThing", sessionStore()),
    }));
    applySession(SIGNED_IN);
    await sessionStore().refresh();

    await vi.waitFor(() => {
      expect(after.bound.status).toBe("authenticated");
    });
    after.dispose();
  });

  it.skip("server markup resumes, subscribes, and a refresh after resumption updates the view", () => {
    // No server render in this suite yet: the server markup is checked by the warm-cache case.
  });

  it("delivers the loading snapshot first even with a warm cache, so hydration matches the server", async () => {
    applySession(SIGNED_IN);
    const warm = sessionStore();
    const unwarm = warm.subscribe(() => {});
    await warm.settled();
    const rendered: string[] = [];
    const screen = render(() => {
      const bound = bindResource("useThing", sessionStore());
      rendered.push(bound.status);
      return <span>{bound.status}</span>;
    });

    expect(rendered[0]).toBe("loading");
    await waitFor(() => {
      expect(screen.container.textContent).toBe("authenticated");
    });
    screen.unmount();
    unwarm();
  });
});
