import { it as mockIt } from "@zitadel/api-mock/vitest-browser";
import { cleanup, render, renderHook } from "@testing-library/react";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { applySession } from "@zitadel/api-mock";
import { sessionStore } from "@zitadel/sdk-core/session";
import { hydrateRoot } from "react-dom/client";
import { renderToString } from "react-dom/server";
import { lazy, type LazyExoticComponent, type ReactElement, Suspense } from "react";
import { describe, expect, vi } from "vitest";

import { useBindResource } from "../hooks/bind-resource";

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
      cleanup();
      const release = sessionStore().subscribe(() => {});
      release();
      await vi.advanceTimersByTimeAsync(1000);
      vi.useRealTimers();
    },
    { auto: true },
  ],
});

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

/**
 * A component that binds the store, then suspends on `blocker`, so the render is held across an
 * eviction and runs again when it resumes.
 */
function Late({
  blocker: Blocker,
}: {
  blocker: LazyExoticComponent<() => ReactElement>;
}): ReactElement {
  const bound = useBindResource("useThing", sessionStore());
  return (
    <span>
      {bound.status}
      <Blocker />
    </span>
  );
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
      useBindResource("useThing", sessionStore());
    }).toThrow(/useThing\(\)/);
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

  it("shares a refresh with a component that mounts after the store was forgotten", async () => {
    applySession(null);
    const release = { open: (): void => {} };
    const gate = new Promise<{ default: () => ReactElement }>((resolve) => {
      release.open = () => resolve({ default: () => <i>released</i> });
    });
    const Blocker = lazy(() => gate);
    const screen = render(
      <Suspense fallback={<i>waiting</i>}>
        <Late blocker={Blocker} />
      </Suspense>,
    );

    const holder = renderHook(() => useBindResource("useThing", sessionStore()));
    await vi.waitFor(() => {
      expect(holder.result.current.status).toBe("unauthenticated");
    });
    vi.useFakeTimers();
    holder.unmount();
    vi.advanceTimersByTime(1000);
    vi.useRealTimers();
    renderHook(() => useBindResource("useThing", sessionStore()));

    release.open();
    await vi.waitFor(() => {
      expect(screen.container.textContent).toContain("unauthenticated");
    });
    applySession(SIGNED_IN);
    await sessionStore().refresh();

    await vi.waitFor(() => {
      expect(screen.container.textContent).toContain("authenticated");
    });
    screen.unmount();
  });

  it("delivers the loading snapshot first even with a warm cache, so hydration matches the server", async () => {
    applySession(SIGNED_IN);
    const warm = sessionStore();
    const unwarm = warm.subscribe(() => {});
    await warm.settled();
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
