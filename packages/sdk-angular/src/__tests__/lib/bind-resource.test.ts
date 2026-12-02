import {
  ApplicationRef,
  createEnvironmentInjector,
  EnvironmentInjector,
  runInInjectionContext,
} from "@angular/core";
import { TestBed } from "@angular/core/testing";
import { applySession } from "@zitadel/api-mock";
import { _resetSessionStoresForTesting, sessionStore } from "@zitadel/sdk-core/session";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { bindResource } from "../../lib/hooks/bind-resource";

const BOB = {
  project_id: "proj-1",
  user_id: "user-1",
  user: {
    user_id: "user-1",
    identifier: "bob@example.com",
    display: "Bob",
  },
};

interface View {
  keys: () => string[];
  refreshType: () => string;
  status: () => string;
  display: () => string | null | undefined;
  unmount: () => void;
}

async function mount(): Promise<View> {
  const injector = createEnvironmentInjector([], TestBed.inject(EnvironmentInjector));
  const result = runInInjectionContext(injector, () => {
    return bindResource("useThing", sessionStore, { projectId: "proj-1" });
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

beforeEach(() => {
  _resetSessionStoresForTesting();
});

afterEach(() => {
  applySession(null);
  _resetSessionStoresForTesting();
});

describe("useBindResource()", () => {
  it("returns the fields of the bound store's snapshot and refresh, nothing else", async () => {
    const view = await mount();

    expect(view.keys()).toEqual(["error", "isRefreshing", "refresh", "session", "status"]);
    view.unmount();
  });

  it("returns the refresh of the store it looked up for the options", async () => {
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

    applySession(BOB);
    await sessionStore({ projectId: "proj-1" }).refresh();
    await vi.waitFor(() => {
      expect(view.status()).toBe("authenticated");
    });

    expect(view.display()).toBe("Bob");
    view.unmount();
  });

  it("keeps the answer for a remount made within one second", async () => {
    applySession(BOB);
    const first = await mount();
    await vi.waitFor(() => {
      expect(first.status()).toBe("authenticated");
    });
    first.unmount();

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
      bindResource("useThing", sessionStore, { projectId: "proj-1" });
    }).toThrow(/useThing\(\)/);
  });
});
