import { it as mockIt } from "@zitadel/api-mock/vitest-browser";
import { render } from "@qwik.dev/core";
import { applySession, clearSession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import { describe, expect, vi } from "vitest";
import { commands } from "vitest/browser";

import { useBindResource } from "../hooks/bind-resource";
import { BindResourceHarness } from "./bind-resource-harness";
import { resume } from "./resume-server-markup";

const PROJECT_ID = "qwik-bind";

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

type RenderPage = Awaited<ReturnType<typeof render>>;

const pages: RenderPage[] = [];

async function mount(): Promise<View> {
  const host = document.createElement("div");
  document.body.appendChild(host);
  const page = await render(host, <BindResourceHarness />);
  pages.push(page);
  return {
    keys: () => {
      return (host.querySelector("[data-keys]")?.textContent ?? "").split(",");
    },
    refreshType: () => {
      return host.querySelector("[data-refresh-type]")?.textContent ?? "";
    },
    status: () => {
      return host.querySelector("[data-status]")?.textContent ?? "";
    },
    display: () => {
      return host.querySelector("[data-display]")?.textContent || undefined;
    },
    unmount: () => {
      page.cleanup();
      host.remove();
    },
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
      for (const page of pages.splice(0)) {
        page.cleanup();
      }
      document.body.replaceChildren();
      clearSession();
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
      useBindResource("useThing", "session");
    }).toThrow(/useThing\(\)/);
  });

  it("shares a refresh with a component that mounts after the store was forgotten", async () => {
    applySession(null);
    const first = sessionStore().subscribe(() => {});
    vi.useFakeTimers();
    first();
    await vi.advanceTimersByTimeAsync(1000);
    vi.useRealTimers();

    const view = await mount();
    await vi.waitFor(() => {
      expect(view.status()).toBe("unauthenticated");
    });

    applySession(SIGNED_IN);
    await sessionStore().refresh();

    await vi.waitFor(() => {
      expect(view.status()).toBe("authenticated");
    });
    view.unmount();
  });

  it("server markup resumes, subscribes, and a refresh after resumption updates the view", async () => {
    applySession(SIGNED_IN);
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = await commands.renderBindHarness();
    resume(host);

    await vi.waitFor(() => {
      expect(host.querySelector("[data-status]")?.textContent).toBe("authenticated");
    });
    applySession(null);
    document.dispatchEvent(new Event("harness-refresh"));

    await vi.waitFor(() => {
      expect(host.querySelector("[data-status]")?.textContent).toBe("unauthenticated");
    });
    host.remove();
  });

  it("delivers the loading snapshot first even with a warm cache, so hydration matches the server", async () => {
    applySession(SIGNED_IN);
    const warm = sessionStore();
    const unwarm = warm.subscribe(() => {});
    await warm.settled();
    const html = await commands.renderBindHarness();

    expect(html).toContain("data-status");
    expect(html).toContain(">loading<");
    expect(html).not.toContain("authenticated");
    unwarm();
  });
});
