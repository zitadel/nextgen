import { it } from "@zitadel/api-mock/vitest-browser";
import {
  ApplicationRef,
  createEnvironmentInjector,
  EnvironmentInjector,
  runInInjectionContext,
} from "@angular/core";
import { TestBed } from "@angular/core/testing";
import { Component } from "@angular/core";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import { afterEach, describe, expect, vi } from "vitest";

import { bindResource } from "../../lib/hooks/bind-resource";

interface View {
  keys: () => string[];
  refreshType: () => string;
  status: () => string;
  display: () => string | null | undefined;
  refresh: () => Promise<unknown>;
  unmount: () => void;
}

async function mount(projectId: string): Promise<View> {
  const injector = createEnvironmentInjector([], TestBed.inject(EnvironmentInjector));
  const result = runInInjectionContext(injector, () => {
    return bindResource("useThing", sessionStore, { projectId });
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
    refresh: () => result.refresh(),
    unmount: () => injector.destroy(),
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
});

describe("useBindResource() after its handle is evicted", () => {
  it("shares a refresh with a component that mounts after the store it looked up was forgotten", async () => {
    applySession(null);
    const projectId = "repro-ang-3";
    const appRef = TestBed.inject(ApplicationRef);
    const holder = createEnvironmentInjector([], TestBed.inject(EnvironmentInjector));
    runInInjectionContext(holder, () => bindResource("useThing", sessionStore, { projectId }));
    appRef.tick();
    await vi.waitFor(() => {
      expect(sessionStore({ projectId }).getSnapshot().status).toBe("unauthenticated");
    });

    const late = createEnvironmentInjector([], TestBed.inject(EnvironmentInjector));
    const lateResult = runInInjectionContext(late, () =>
      bindResource("useThing", sessionStore, { projectId }),
    );
    vi.useFakeTimers();
    holder.destroy();
    vi.advanceTimersByTime(1000);
    vi.useRealTimers();

    const other = createEnvironmentInjector([], TestBed.inject(EnvironmentInjector));
    runInInjectionContext(other, () => bindResource("useThing", sessionStore, { projectId }));
    appRef.tick();
    await vi.waitFor(() => {
      appRef.tick();
      expect(lateResult.status()).toBe("unauthenticated");
    });

    applySession({
      project_id: projectId,
      user_id: "user-1",
      user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
    });
    await sessionStore({ projectId }).refresh();
    await vi.waitFor(() => {
      appRef.tick();
      expect(lateResult.status()).toBe("authenticated");
    });
    other.destroy();
    late.destroy();
  });
  it("refreshes the store it subscribed to after configureZitadel() runs", async () => {
    applySession(null);
    const view = await mount("");
    await vi.waitFor(() => {
      TestBed.inject(ApplicationRef).tick();
      expect(view.status()).toBe("error");
    });

    configureZitadel({ projectId: "ng-late" });
    applySession({
      project_id: "ng-late",
      user_id: "user-1",
      user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
    });
    await view.refresh();

    await vi.waitFor(() => {
      TestBed.inject(ApplicationRef).tick();
      expect(view.status()).toBe("authenticated");
    });
    view.unmount();
  });

  it.skip("server markup resumes, subscribes, and a refresh after resumption updates the view", () => {
    // No server render in this suite yet: the server markup is checked by the warm-cache case.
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
    @Component({ template: "{{ show() }}" })
    class Probe {
      readonly bound = bindResource("useThing", sessionStore, { projectId: "t25-0" });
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
