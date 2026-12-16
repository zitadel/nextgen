import { it } from "@zitadel/api-mock/vitest-browser";
import {
  ApplicationRef,
  Component,
  createEnvironmentInjector,
  EnvironmentInjector,
  runInInjectionContext,
} from "@angular/core";
import { TestBed } from "@angular/core/testing";
import { provideRouter, Router } from "@angular/router";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import { describe, expect, vi } from "vitest";

import { bindResource } from "../../../lib/hooks/bind-resource";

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
    return bindResource("useThing", "session");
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
      bindResource("useThing", "session");
    }).toThrow(/useThing\(\)/);
  });

  it("shares a refresh with a component that mounts after another left", async () => {
    applySession(null);
    await sessionStore().refresh();
    const appRef = TestBed.inject(ApplicationRef);
    const holder = createEnvironmentInjector([], TestBed.inject(EnvironmentInjector));
    runInInjectionContext(holder, () => {
      return bindResource("useThing", "session");
    });
    holder.destroy();

    const after = createEnvironmentInjector([], TestBed.inject(EnvironmentInjector));
    const afterResult = runInInjectionContext(after, () => {
      return bindResource("useThing", "session");
    });
    applySession(SIGNED_IN);
    await sessionStore().refresh();

    await vi.waitFor(() => {
      appRef.tick();
      expect(afterResult.status()).toBe("authenticated");
    });
    after.destroy();
  });

  it("shares a refresh with a component that stays after another leaves", async () => {
    applySession(null);
    await sessionStore().refresh();
    const appRef = TestBed.inject(ApplicationRef);
    const holder = createEnvironmentInjector([], TestBed.inject(EnvironmentInjector));
    runInInjectionContext(holder, () => {
      return bindResource("useThing", "session");
    });
    const late = createEnvironmentInjector([], TestBed.inject(EnvironmentInjector));
    const lateResult = runInInjectionContext(late, () => {
      return bindResource("useThing", "session");
    });
    holder.destroy();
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
    late.destroy();
  });
});

describe("bindResource() outside a component", () => {
  it("returns one shared binding to every call in an environment injection context", () => {
    const first = TestBed.runInInjectionContext(() => bindResource("useThing", "session"));
    const second = TestBed.runInInjectionContext(() => bindResource("useThing", "session"));

    expect(second).toBe(first);
  });

  it("stops following the store when the environment injector that asked is destroyed", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    const injector = createEnvironmentInjector([], TestBed.inject(EnvironmentInjector));
    const bound = runInInjectionContext(injector, () => bindResource("useThing", "session"));
    await vi.waitFor(() => {
      TestBed.inject(ApplicationRef).tick();
      expect(bound.status()).toBe("authenticated");
    });

    injector.destroy();
    applySession(null);
    await sessionStore().refresh();

    expect(bound.status()).toBe("authenticated");
  });

  it.each(["session", "user", "mySessions"] as const)(
    "adds no subscription per navigation when a route guard reads %s",
    async (kind) => {
      const bound: object[] = [];
      TestBed.configureTestingModule({
        providers: [
          provideRouter([
            {
              path: ":page",
              component: Page,
              runGuardsAndResolvers: "always",
              canActivate: [
                () => {
                  bound.push(bindResource("useThing", kind));
                  return true;
                },
              ],
            },
          ]),
        ],
      });
      const router = TestBed.inject(Router);

      await router.navigateByUrl("/one");
      await router.navigateByUrl("/two");
      await router.navigateByUrl("/three");

      expect(bound).toHaveLength(3);
      expect(new Set(bound).size).toBe(1);
    },
  );
});

@Component({ template: "" })
class Page {}
