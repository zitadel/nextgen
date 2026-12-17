import { it as mockIt } from "@zitadel/api-mock/vitest-browser";
import { render } from "@qwik.dev/core";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import { describe, expect, vi } from "vitest";
import { commands } from "vitest/browser";

import { useBindResource } from "../../hooks/bind-resource";
import { BindResourceHarness } from "./bind-resource-harness";
import { resume } from "../resume-server-markup";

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
 * `it` that removes the pages a test rendered once it ends, so no test sees another's pages.
 */
const it = mockIt.extend<{ removePages: undefined }>({
  removePages: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
    async ({}, use) => {
      await use(undefined);
      for (const page of pages.splice(0)) {
        page.cleanup();
      }
      document.body.replaceChildren();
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
      useBindResource("useThing", "session");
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
    applySession(SIGNED_IN);
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = await commands.renderBindHarness();
    resume(host);

    await expect
      .poll(() => {
        return host.querySelector("[data-status]")?.textContent;
      })
      .toBe("authenticated");
    applySession(null);
    document.dispatchEvent(new Event("harness-refresh"));

    await expect
      .poll(() => {
        return host.querySelector("[data-status]")?.textContent;
      })
      .toBe("unauthenticated");
    host.remove();
  });

  it("delivers the loading snapshot first even with a warm cache, so hydration matches the server", async () => {
    applySession(SIGNED_IN);
    const warm = sessionStore();
    const unwarm = warm.subscribe(() => {});
    await warm.refresh();
    const html = await commands.renderBindHarness();

    expect(html).toContain("data-status");
    expect(html).toContain(">loading<");
    expect(html).not.toContain("authenticated");
    unwarm();
  });
});
