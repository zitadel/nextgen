import { it } from "@zitadel/api-mock/vitest-browser";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import { afterEach, describe, expect, vi } from "vitest";
import { createApp, createSSRApp, defineComponent, effectScope, h, Suspense } from "vue";
import { renderToString } from "vue/server-renderer";

import { bindResource } from "../hooks/bind-resource";

interface View {
  keys: () => string[];
  refreshType: () => string;
  status: () => string;
  display: () => string | null | undefined;
  refresh: () => Promise<unknown>;
  unmount: () => void;
}

async function mount(projectId: string): Promise<View> {
  const scope = effectScope();
  const result = scope.run(() => {
    return bindResource("useThing", sessionStore, { projectId });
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
      bindResource("useThing", sessionStore, { projectId: "t5-0" });
    }).toThrow(/useThing\(\)/);
  });
  it("shares a refresh with a component that mounts after the store it looked up was forgotten", async () => {
    applySession(null);
    const projectId = "t21-0";
    const release = { open: (): void => {} };
    const gate = new Promise<void>((resolve) => {
      release.open = resolve;
    });
    const Late = defineComponent({
      async setup() {
        const bound = bindResource("useThing", sessionStore, { projectId });
        await gate;
        return () => h("span", bound.status.value);
      },
    });
    const host = document.createElement("div");
    document.body.appendChild(host);
    const app = createApp(() => h(Suspense, null, { default: () => h(Late) }));
    app.mount(host);

    const holder = effectScope();
    holder.run(() => bindResource("useThing", sessionStore, { projectId }));
    await vi.waitFor(() => {
      expect(sessionStore({ projectId }).getSnapshot().status).toBe("unauthenticated");
    });
    vi.useFakeTimers();
    holder.stop();
    await vi.advanceTimersByTimeAsync(1000);
    vi.useRealTimers();
    const other = effectScope();
    other.run(() => bindResource("useThing", sessionStore, { projectId }));

    release.open();
    await vi.waitFor(() => {
      expect(host.textContent).toBe("unauthenticated");
    });
    applySession({
      project_id: projectId,
      user_id: "user-1",
      user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
    });
    await sessionStore({ projectId }).refresh();

    await vi.waitFor(() => {
      expect(host.textContent).toBe("authenticated");
    });
    app.unmount();
    other.stop();
  });
  it("refreshes the store it subscribed to after configureZitadel() runs", async () => {
    applySession(null);
    const view = await mount("");
    await vi.waitFor(() => {
      expect(view.status()).toBe("error");
    });

    configureZitadel({ projectId: "vue-late" });
    applySession({
      project_id: "vue-late",
      user_id: "user-1",
      user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
    });
    await view.refresh();

    await vi.waitFor(() => {
      expect(view.status()).toBe("authenticated");
    });
    view.unmount();
  });

  it("server markup resumes, subscribes, and a refresh after resumption updates the view", async () => {
    applySession(null);
    const projectId = "t26-0";
    const bounds: { refresh: () => Promise<unknown> }[] = [];
    const Page = defineComponent({
      setup() {
        const bound = bindResource("useThing", sessionStore, { projectId });
        bounds.push(bound);
        return () => h("span", bound.status.value);
      },
    });
    const html = await renderToString(createSSRApp(Page));
    applySession({
      project_id: projectId,
      user_id: "user-1",
      user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
    });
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
    applySession({
      project_id: "t25-0",
      user_id: "user-1",
      user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
    });
    const warm = sessionStore({ projectId: "t25-0" });
    const unwarm = warm.subscribe(() => {});
    await warm.settled();
    const rendered: string[] = [];
    const Probe = defineComponent({
      setup() {
        const bound = bindResource("useThing", sessionStore, { projectId: "t25-0" });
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
