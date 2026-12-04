import { it } from "@zitadel/api-mock/vitest-browser";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import { describe, expect, vi } from "vitest";
import { createSSRApp, defineComponent, effectScope, h } from "vue";
import { renderToString } from "vue/server-renderer";

import { bindResource } from "../../hooks/bind-resource";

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
    const holder = await mount();
    holder.unmount();

    const after = await mount();
    applySession(SIGNED_IN);
    await sessionStore().refresh();

    await vi.waitFor(() => {
      expect(after.status()).toBe("authenticated");
    });
    after.unmount();
  });

  it("shares a refresh with a component that stays after another leaves", async () => {
    applySession(null);
    await sessionStore().refresh();
    const holder = await mount();
    const late = await mount();
    holder.unmount();
    await vi.waitFor(() => {
      expect(late.status()).toBe("unauthenticated");
    });

    applySession(SIGNED_IN);
    await sessionStore().refresh();
    await vi.waitFor(() => {
      expect(late.status()).toBe("authenticated");
    });
    late.unmount();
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

  it("delivers the loading snapshot first even with a warm cache, so hydration matches the server", async () => {
    applySession(SIGNED_IN);
    const warm = sessionStore();
    const unwarm = warm.subscribe(() => {});
    await warm.refresh();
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
