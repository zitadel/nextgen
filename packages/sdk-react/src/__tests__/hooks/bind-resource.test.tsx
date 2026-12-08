import { it } from "@zitadel/api-mock/vitest-browser";
import { renderHook } from "@testing-library/react";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { applySession } from "@zitadel/api-mock";
import { sessionStore } from "@zitadel/sdk-core/session";
import { hydrateRoot } from "react-dom/client";
import { renderToString } from "react-dom/server";
import type { ReactElement } from "react";
import { describe, expect, vi } from "vitest";

import { useBindResource } from "../../hooks/bind-resource";

const PROJECT_ID = "react-bind";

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
  const { result, unmount } = renderHook(() => {
    return useBindResource("useThing", sessionStore());
  });
  return {
    keys: () => Object.keys(result.current).sort(),
    refreshType: () => typeof result.current.refresh,
    status: () => result.current.status,
    display: () => result.current.session?.display,
    refresh: () => result.current.refresh(),
    unmount,
  };
}

/**
 * A component that renders the bound status, reporting each render to `onRender`.
 */
function Probe({
  onRender,
}: {
  onRender: (bound: { status: string; refresh: () => Promise<unknown> }) => void;
}): ReactElement {
  const bound = useBindResource("useThing", sessionStore());
  onRender(bound);
  return <span>{bound.status}</span>;
}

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
      useBindResource("useThing", sessionStore());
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
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = renderToString(<Probe onRender={() => {}} />);
    applySession(SIGNED_IN);
    const bounds: { refresh: () => Promise<unknown> }[] = [];
    const root = hydrateRoot(host, <Probe onRender={(bound) => bounds.push(bound)} />);
    await sessionStore().refresh();

    await vi.waitFor(() => {
      expect(host.textContent).toBe("authenticated");
    });
    applySession(null);
    await bounds.at(-1)?.refresh();

    await vi.waitFor(() => {
      expect(host.textContent).toBe("unauthenticated");
    });
    root.unmount();
    host.remove();
  });

  it("delivers the loading snapshot first even with a warm cache, so hydration matches the server", async () => {
    applySession(SIGNED_IN);
    const warm = sessionStore();
    const unwarm = warm.subscribe(() => {});
    await warm.refresh();
    const rendered: string[] = [];
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = renderToString(<Probe onRender={(bound) => rendered.push(bound.status)} />);
    rendered.length = 0;

    const recoverable: unknown[] = [];
    const root = hydrateRoot(host, <Probe onRender={(bound) => rendered.push(bound.status)} />, {
      onRecoverableError: (error) => {
        recoverable.push(error);
      },
    });
    await vi.waitFor(() => {
      expect(rendered.length).toBeGreaterThan(0);
    });
    expect(rendered[0]).toBe("loading");
    await vi.waitFor(() => {
      expect(host.textContent).toBe("authenticated");
    });
    expect(recoverable).toEqual([]);
    root.unmount();
    host.remove();
    unwarm();
  });
});
