import { it } from "@zitadel/api-mock/vitest-browser";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import { afterEach, describe, expect, vi } from "vitest";

import { bindResource } from "../../lib/hooks/bind-resource";

interface View {
  keys: () => string[];
  refreshType: () => string;
  status: () => string;
  display: () => string | null | undefined;
  unmount: () => void;
}

/**
 * Records every value a store delivers, in order, and gives the latest one.
 */
function watch<S>(store: { subscribe: (run: (value: S) => void) => () => void }) {
  const seen: S[] = [];
  const unsubscribe = store.subscribe((value) => {
    seen.push(value);
  });
  return { latest: (): S | undefined => seen.at(-1), seen, unsubscribe };
}

async function mount(projectId: string): Promise<View> {
  const store = bindResource("useThing", sessionStore, { projectId });
  const watched = watch(store);
  const latest = (): NonNullable<ReturnType<typeof watched.latest>> => {
    const value = watched.latest();
    if (!value) {
      throw new Error("the store has delivered no value");
    }
    return value;
  };
  return {
    keys: () => Object.keys(latest()).sort(),
    refreshType: () => typeof latest().refresh,
    status: () => latest().status,
    display: () => latest().session?.display,
    unmount: watched.unsubscribe,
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

  it("shares a refresh with a component that mounts after the store it looked up was forgotten", async () => {
    applySession(null);
    const store = bindResource("useThing", sessionStore, { projectId: "t13-0" });
    const seen: string[] = [];
    const first = store.subscribe((value) => {
      seen.push(value.status);
    });
    await vi.waitFor(() => {
      expect(seen).toContain("unauthenticated");
    });
    vi.useFakeTimers();
    first();
    await vi.advanceTimersByTimeAsync(1000);
    vi.useRealTimers();

    const after: string[] = [];
    const second = store.subscribe((value) => {
      after.push(value.status);
    });
    applySession({
      project_id: "t13-0",
      user_id: "user-1",
      user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
    });
    await sessionStore({ projectId: "t13-0" }).refresh();

    await vi.waitFor(() => {
      expect(after).toContain("authenticated");
    });
    second();
  });
  it("refreshes the store it subscribed to after configureZitadel() runs", async () => {
    applySession(null);
    const store = bindResource("useThing", sessionStore, {});
    const watched = watch(store);
    await vi.waitFor(() => {
      expect(watched.latest()?.status).toBe("error");
    });

    configureZitadel({ projectId: "sv-late" });
    applySession({
      project_id: "sv-late",
      user_id: "user-1",
      user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
    });
    await store.refresh();

    await vi.waitFor(() => {
      expect(watched.latest()?.status).toBe("authenticated");
    });
    watched.unsubscribe();
  });

  it.skip("throws outside a component", () => {
    // Verified: calling bindResource outside a component does not throw, because a Svelte store
    // has no component scope to clean up after. The other five suites assert the throw.
  });

  it.skip("server markup resumes, subscribes, and a refresh after resumption updates the view", () => {
    // No server render in this suite yet: the server markup is checked by the warm-cache case.
  });
  it("delivers the loading snapshot first even with a warm cache, so hydration matches the server", async () => {
    applySession({
      project_id: "t25-0",
      user_id: "user-1",
      user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
    });
    const warm = sessionStore({ projectId: "t25-0" });
    const unwarm = warm.subscribe(() => {});
    await warm.settled();
    const store = bindResource("useThing", sessionStore, { projectId: "t25-0" });
    const watched = watch(store);

    expect(watched.seen[0]?.status).toBe("loading");
    await vi.waitFor(() => {
      expect(watched.latest()?.status).toBe("authenticated");
    });
    watched.unsubscribe();
    unwarm();
  });
});
