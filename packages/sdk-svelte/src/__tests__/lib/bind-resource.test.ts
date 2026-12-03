import { it as mockIt } from "@zitadel/api-mock/vitest-browser";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore, userStore } from "@zitadel/sdk-core/session";
import { get } from "svelte/store";
import { describe, expect, vi } from "vitest";

import { bindResource } from "../../lib/hooks/bind-resource";

const PROJECT_ID = "svelte-bind";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

interface View {
  keys: () => string[];
  refreshType: () => string;
  status: () => string;
  display: () => string | null | undefined;
  unmount: () => void;
}

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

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

async function mount(): Promise<View> {
  const store = bindResource("useThing", sessionStore());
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

/**
 * `it` that leaves the session store forgotten after each test, so the next test starts from loading.
 *
 * A test releases its subscribers on real timers, which starts the store's one-second hold there.
 * Holding and releasing the stores again on fake timers starts the hold anew, and advancing past
 * both holds (the user view's, then the session's) forgets the answer without waiting.
 */
const it = mockIt.extend<{ forgetSession: undefined }>({
  forgetSession: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
    async ({}, use) => {
      await use(undefined);
      applySession(null);
      vi.useFakeTimers();
      const releaseUser = userStore().subscribe(() => {});
      const releaseSession = sessionStore().subscribe(() => {});
      releaseUser();
      releaseSession();
      await vi.advanceTimersByTimeAsync(2000);
      vi.useRealTimers();
    },
    { auto: true },
  ],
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

  it("shares a refresh with a component that mounts after the store was forgotten", async () => {
    applySession(null);
    const store = bindResource("useThing", sessionStore());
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
    applySession(SIGNED_IN);
    await sessionStore().refresh();

    await vi.waitFor(() => {
      expect(after).toContain("authenticated");
    });
    second();
  });

  it("answers a one-shot get() outside a component with the store's current answer", async () => {
    applySession(SIGNED_IN);
    const warm = sessionStore();
    const unwarm = warm.subscribe(() => {});
    await warm.refresh();

    const value = get(bindResource("useThing", sessionStore()));
    unwarm();

    expect(value.status).toBe("authenticated");
  });

  it("hands a subscriber outside a component the store's answer once", async () => {
    applySession(SIGNED_IN);
    const warm = sessionStore();
    const unwarm = warm.subscribe(() => {});
    await warm.refresh();
    const seen: string[] = [];

    const stop = bindResource("useThing", sessionStore()).subscribe((value) => {
      seen.push(value.status);
    });
    await warm.settled();
    stop();
    unwarm();

    expect(seen).toEqual(["authenticated"]);
  });
});
