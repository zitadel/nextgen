import { configureZitadel } from "@zitadel/sdk-core/config";
import { commands } from "vitest/browser";

import { resume } from "./resume-server-markup";
import { it } from "@zitadel/api-mock/vitest-browser";
import { render } from "@qwik.dev/core";
import { applySession } from "@zitadel/api-mock";
import { sessionStore } from "@zitadel/sdk-core/session";
import { afterEach, describe, expect, vi } from "vitest";

import { useBindResource } from "../hooks/bind-resource";
import { BindResourceHarness } from "./bind-resource-harness";

interface View {
  keys: () => string[];
  refreshType: () => string;
  status: () => string;
  display: () => string | null | undefined;
  unmount: () => void;
}

async function mount(projectId: string): Promise<View> {
  const host = document.createElement("div");
  document.body.appendChild(host);
  await render(host, <BindResourceHarness projectId={projectId} />);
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
    unmount: () => host.remove(),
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
      useBindResource("useThing", "session", { projectId: "t5-0" });
    }).toThrow(/useThing\(\)/);
  });
});

describe("useBindResource() after its handle is evicted", () => {
  it("shares a refresh with a component that mounts after the store it looked up was forgotten", async () => {
    applySession(null);
    const projectId = "qwik-evicted";
    const stopHolder = sessionStore({ projectId }).subscribe(() => {});
    vi.useFakeTimers();
    stopHolder();
    await vi.advanceTimersByTimeAsync(1000);
    vi.useRealTimers();
    sessionStore({ projectId }).subscribe(() => {});
    const view = await mount(projectId);
    await vi.waitFor(() => {
      expect(view.status()).toBe("unauthenticated");
    });

    applySession({
      project_id: projectId,
      user_id: "user-1",
      user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
    });
    await sessionStore({ projectId }).refresh();

    await vi.waitFor(() => {
      expect(view.status()).toBe("authenticated");
    });
    view.unmount();
  });
});

describe("useBindResource() after configureZitadel()", () => {
  it("refreshes the store it subscribed to after configureZitadel() runs", async () => {
    applySession(null);
    const view = await mount("");
    await vi.waitFor(() => {
      expect(view.status()).toBe("error");
    });

    configureZitadel({ projectId: "qwik-late-repro" });
    applySession({
      project_id: "qwik-late-repro",
      user_id: "user-1",
      user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
    });
    document.dispatchEvent(new Event("harness-refresh"));

    await vi.waitFor(() => {
      expect(view.status()).toBe("authenticated");
    });
    view.unmount();
  });
});

describe("useBindResource() on server markup", () => {
  it("server markup resumes, subscribes, and a refresh after resumption updates the view", async () => {
    applySession({
      project_id: "qwik-ssr-repro",
      user_id: "user-1",
      user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
    });
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = await commands.renderBindHarness("qwik-ssr-repro");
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
    applySession({
      project_id: "qwik-warm",
      user_id: "user-1",
      user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
    });
    const warm = sessionStore({ projectId: "qwik-warm" });
    const unwarm = warm.subscribe(() => {});
    await warm.settled();
    const html = await commands.renderBindHarness("qwik-warm");

    expect(html).toContain("data-status");
    expect(html).toContain(">loading<");
    expect(html).not.toContain("authenticated");
    unwarm();
  });
});
