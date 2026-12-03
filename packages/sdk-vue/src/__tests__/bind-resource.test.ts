import { it as mockIt } from "@zitadel/api-mock/vitest-browser";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import { describe, expect, vi } from "vitest";
import { createApp, createSSRApp, defineComponent, effectScope, h, Suspense } from "vue";
import { renderToString } from "vue/server-renderer";

import { bindResource } from "../hooks/bind-resource";

const PROJECT_ID = "vue-bind";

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
  const scope = effectScope();
  const result = scope.run(() => {
    return bindResource("useThing", sessionStore());
  });
  if (!result) {
    throw new Error("bindResource returned nothing inside the scope");
  }
  return {
    keys: () => Object.keys(result).sort(),
    refreshType: () => typeof result.refresh,
    status: () => result.status.value,
    display: () => result.session.value?.display,
    refresh: () => result.refresh(),
    unmount: () => scope.stop(),
  };
}

/**
 * `it` that leaves the session store forgotten after each test, so the next test starts from loading.
 *
 * A test releases its subscribers on real timers, which starts the store's one-second hold there.
 * Holding and releasing the store again on fake timers starts the hold anew, and advancing past it
 * forgets the answer without waiting.
 */
const it = mockIt.extend<{ forgetSession: undefined }>({
  forgetSession: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
    async ({}, use) => {
      await use(undefined);
      vi.useFakeTimers();
      applySession(null);
      const release = sessionStore().subscribe(() => {});
      release();
      await vi.advanceTimersByTimeAsync(1000);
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

  it("throws outside a component", () => {
    expect(() => {
      bindResource("useThing", sessionStore());
    }).toThrow(/useThing\(\)/);
  });

  it("server markup resumes, subscribes, and a refresh after resumption updates the view", async () => {
    applySession(null);
    const bounds: { refresh: () => Promise<unknown> }[] = [];
    const Page = defineComponent({
      setup() {
        const bound = bindResource("useThing", sessionStore());
        bounds.push(bound);
        return () => h("span", bound.status.value);
      },
    });
    const html = await renderToString(createSSRApp(Page));
    applySession(SIGNED_IN);
    const host = document.createElement("div");
    host.innerHTML = html;
    document.body.appendChild(host);
    const app = createSSRApp(Page);
    app.mount(host);

    await vi.waitFor(() => {
      expect(host.textContent).toBe("authenticated");
    });
    applySession(null);
    await bounds.at(-1)?.refresh();

    await vi.waitFor(() => {
      expect(host.textContent).toBe("unauthenticated");
    });
    app.unmount();
    host.remove();
  });

  it("shares a refresh with a component that mounts after the store was forgotten", async () => {
    applySession(null);
    const release = { open: (): void => {} };
    const gate = new Promise<void>((resolve) => {
      release.open = resolve;
    });
    const Late = defineComponent({
      async setup() {
        const bound = bindResource("useThing", sessionStore());
        await gate;
        return () => h("span", bound.status.value);
      },
    });
    const host = document.createElement("div");
    document.body.appendChild(host);
    const app = createApp(() => h(Suspense, null, { default: () => h(Late) }));
    app.mount(host);

    const holder = effectScope();
    holder.run(() => bindResource("useThing", sessionStore()));
    await vi.waitFor(() => {
      expect(sessionStore().getSnapshot().status).toBe("unauthenticated");
    });
    vi.useFakeTimers();
    holder.stop();
    await vi.advanceTimersByTimeAsync(1000);
    vi.useRealTimers();
    const other = effectScope();
    other.run(() => bindResource("useThing", sessionStore()));

    release.open();
    await vi.waitFor(() => {
      expect(host.textContent).toBe("unauthenticated");
    });
    applySession(SIGNED_IN);
    await sessionStore().refresh();

    await vi.waitFor(() => {
      expect(host.textContent).toBe("authenticated");
    });
    app.unmount();
    other.stop();
  });

  it("delivers the loading snapshot first even with a warm cache, so hydration matches the server", async () => {
    applySession(SIGNED_IN);
    const warm = sessionStore();
    const unwarm = warm.subscribe(() => {});
    await warm.settled();
    const rendered: string[] = [];
    const Probe = defineComponent({
      setup() {
        const bound = bindResource("useThing", sessionStore());
        return () => {
          rendered.push(bound.status.value);
          return h("span", bound.status.value);
        };
      },
    });
    const html = await renderToString(createSSRApp(Probe));
    rendered.length = 0;
    const host = document.createElement("div");
    host.innerHTML = html;
    document.body.appendChild(host);

    const app = createSSRApp(Probe);
    app.mount(host);

    expect(rendered[0]).toBe("loading");
    await vi.waitFor(() => {
      expect(host.textContent).toBe("authenticated");
    });
    app.unmount();
    host.remove();
    unwarm();
  });
});
