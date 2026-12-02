import { it } from "@zitadel/api-mock/vitest-browser";
import { render, renderHook } from "@testing-library/react";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { applySession } from "@zitadel/api-mock";
import { sessionStore } from "@zitadel/sdk-core/session";
import { hydrateRoot } from "react-dom/client";
import { renderToString } from "react-dom/server";
import { lazy, type LazyExoticComponent, type ReactElement, Suspense } from "react";
import { afterEach, describe, expect, vi } from "vitest";

import { useBindResource } from "../hooks/bind-resource";

interface View {
  keys: () => string[];
  refreshType: () => string;
  status: () => string;
  display: () => string | null | undefined;
  refresh: () => Promise<unknown>;
  unmount: () => void;
}

async function mount(projectId: string): Promise<View> {
  const { result, unmount } = renderHook(() => {
    return useBindResource("useThing", sessionStore, { projectId });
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

afterEach(() => {
  applySession(null);
});

/**
 * A component that renders the bound status, reporting each render to `onRender`.
 */
function Probe({
  projectId,
  onRender,
}: {
  projectId: string;
  onRender: (bound: { status: string; refresh: () => Promise<unknown> }) => void;
}): ReactElement {
  const bound = useBindResource("useThing", sessionStore, { projectId });
  onRender(bound);
  return <span>{bound.status}</span>;
}

/**
 * A component that binds the store, then suspends on `blocker`, so the render is held across an
 * eviction and runs again when it resumes.
 */
function Late({
  projectId,
  blocker: Blocker,
}: {
  projectId: string;
  blocker: LazyExoticComponent<() => ReactElement>;
}): ReactElement {
  const bound = useBindResource("useThing", sessionStore, { projectId });
  return (
    <span>
      {bound.status}
      <Blocker />
    </span>
  );
}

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
      useBindResource("useThing", sessionStore, { projectId: "t5-0" });
    }).toThrow(/useThing\(\)/);
  });
  it("refreshes the store it subscribed to after configureZitadel() runs", async () => {
    applySession(null);
    const view = await mount("");
    await vi.waitFor(() => {
      expect(view.status()).toBe("error");
    });

    configureZitadel({ projectId: "react-late" });
    applySession({
      project_id: "react-late",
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
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = renderToString(<Probe projectId="t26-0" onRender={() => {}} />);
    applySession({
      project_id: "t26-0",
      user_id: "user-1",
      user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
    });
    const bounds: { refresh: () => Promise<unknown> }[] = [];
    const root = hydrateRoot(
      host,
      <Probe projectId="t26-0" onRender={(bound) => bounds.push(bound)} />,
    );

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
  it("shares a refresh with a component that mounts after the store it looked up was forgotten", async () => {
    applySession(null);
    const projectId = "t24-0";
    const release = { open: (): void => {} };
    const gate = new Promise<{ default: () => ReactElement }>((resolve) => {
      release.open = () => resolve({ default: () => <i>released</i> });
    });
    const Blocker = lazy(() => gate);
    const screen = render(
      <Suspense fallback={<i>waiting</i>}>
        <Late projectId={projectId} blocker={Blocker} />
      </Suspense>,
    );

    const holder = renderHook(() => useBindResource("useThing", sessionStore, { projectId }));
    await vi.waitFor(() => {
      expect(holder.result.current.status).toBe("unauthenticated");
    });
    vi.useFakeTimers();
    holder.unmount();
    vi.advanceTimersByTime(1000);
    vi.useRealTimers();
    renderHook(() => useBindResource("useThing", sessionStore, { projectId }));

    release.open();
    await vi.waitFor(() => {
      expect(screen.container.textContent).toContain("unauthenticated");
    });
    applySession({
      project_id: projectId,
      user_id: "user-1",
      user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
    });
    await sessionStore({ projectId }).refresh();

    await vi.waitFor(() => {
      expect(screen.container.textContent).toContain("authenticated");
    });
    screen.unmount();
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
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = renderToString(
      <Probe projectId="t25-0" onRender={(bound) => rendered.push(bound.status)} />,
    );
    rendered.length = 0;

    const recoverable: unknown[] = [];
    const root = hydrateRoot(
      host,
      <Probe projectId="t25-0" onRender={(bound) => rendered.push(bound.status)} />,
      {
        onRecoverableError: (error) => {
          recoverable.push(error);
        },
      },
    );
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
