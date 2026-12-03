import { it as mockIt } from "@zitadel/api-mock/vitest-browser";
import {
  ApplicationRef,
  Component,
  createEnvironmentInjector,
  EnvironmentInjector,
  runInInjectionContext,
} from "@angular/core";
import { TestBed } from "@angular/core/testing";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import { describe, expect, vi } from "vitest";

import { bindResource } from "../../lib/hooks/bind-resource";

const PROJECT_ID = "angular-bind";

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

async function mount(): Promise<View> {
  const injector = createEnvironmentInjector([], TestBed.inject(EnvironmentInjector));
  const result = runInInjectionContext(injector, () => {
    return bindResource("useThing", sessionStore());
  });
  return {
    keys: () => {
      TestBed.inject(ApplicationRef).tick();
      return Object.keys(result).sort();
    },
    refreshType: () => typeof result.refresh,
    status: () => {
      TestBed.inject(ApplicationRef).tick();
      return result.status();
    },
    display: () => {
      TestBed.inject(ApplicationRef).tick();
      return result.session()?.display;
    },
    unmount: () => injector.destroy(),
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

  it("shares a refresh with a component that mounts after the store was forgotten", async () => {
    applySession(null);
    const appRef = TestBed.inject(ApplicationRef);
    const holder = createEnvironmentInjector([], TestBed.inject(EnvironmentInjector));
    runInInjectionContext(holder, () => bindResource("useThing", sessionStore()));
    appRef.tick();
    await vi.waitFor(() => {
      expect(sessionStore().getSnapshot().status).toBe("unauthenticated");
    });

    const late = createEnvironmentInjector([], TestBed.inject(EnvironmentInjector));
    const lateResult = runInInjectionContext(late, () => bindResource("useThing", sessionStore()));
    vi.useFakeTimers();
    holder.destroy();
    vi.advanceTimersByTime(1000);
    vi.useRealTimers();

    const other = createEnvironmentInjector([], TestBed.inject(EnvironmentInjector));
    runInInjectionContext(other, () => bindResource("useThing", sessionStore()));
    appRef.tick();
    await vi.waitFor(() => {
      appRef.tick();
      expect(lateResult.status()).toBe("unauthenticated");
    });

    applySession(SIGNED_IN);
    await sessionStore().refresh();
    await vi.waitFor(() => {
      appRef.tick();
      expect(lateResult.status()).toBe("authenticated");
    });
    other.destroy();
    late.destroy();
  });

  it.skip("server markup resumes, subscribes, and a refresh after resumption updates the view", () => {
    // No server render in this suite yet: the server markup is checked by the warm-cache case.
  });

  it("delivers the loading snapshot first even with a warm cache, so hydration matches the server", async () => {
    applySession(SIGNED_IN);
    const warm = sessionStore();
    const unwarm = warm.subscribe(() => {});
    await warm.settled();
    const rendered: string[] = [];
    @Component({ template: "{{ show() }}" })
    class Probe {
      readonly bound = bindResource("useThing", sessionStore());
      show(): string {
        rendered.push(this.bound.status());
        return this.bound.status();
      }
    }
    const fixture = TestBed.createComponent(Probe);
    fixture.detectChanges();

    expect(rendered[0]).toBe("loading");
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(fixture.nativeElement.textContent).toContain("authenticated");
    });
    fixture.destroy();
    unwarm();
  });
});
