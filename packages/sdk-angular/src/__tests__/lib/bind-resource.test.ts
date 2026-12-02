import {
  ApplicationRef,
  createEnvironmentInjector,
  EnvironmentInjector,
  runInInjectionContext,
} from "@angular/core";
import { TestBed } from "@angular/core/testing";
import { applySession } from "@zitadel/api-mock";
import { _resetSessionStoresForTesting, sessionStore } from "@zitadel/sdk-core/session";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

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

beforeEach(() => {
  _resetSessionStoresForTesting();
});

afterEach(() => {
  applySession(null);
  _resetSessionStoresForTesting();
});

function bind(injector: EnvironmentInjector = TestBed.inject(EnvironmentInjector)) {
  return runInInjectionContext(injector, () => {
    return bindResource("useThing", sessionStore, { projectId: "proj-1" });
  });
}

async function settle(): Promise<void> {
  TestBed.inject(ApplicationRef).tick();
  await new Promise((resolve) => {
    setTimeout(resolve, 0);
  });
}

describe("useBindResource()", () => {
  it("returns the fields of the bound store's snapshot and refresh, nothing else", () => {
    expect(Object.keys(bind()).sort()).toEqual([
      "error",
      "isRefreshing",
      "refresh",
      "session",
      "status",
    ]);
  });

  it("returns the refresh of the store it looked up for the options", () => {
    expect(bind().refresh).toBe(sessionStore({ projectId: "proj-1" }).refresh);
  });

  it("shows a change of the store after a refresh", async () => {
    applySession(null);
    const result = bind();
    await settle();
    await result.refresh();
    expect(result.status()).toBe("unauthenticated");

    applySession(BOB);
    await result.refresh();

    expect(result.status()).toBe("authenticated");
    expect(result.session()?.display).toBe("Bob");
  });

  it("keeps the answer for a remount made within one second", async () => {
    applySession(BOB);
    const first = createEnvironmentInjector([], TestBed.inject(EnvironmentInjector));
    const firstResult = bind(first);
    await settle();
    await firstResult.refresh();
    first.destroy();

    const second = bind();
    await settle();

    expect(second.status()).toBe("authenticated");
  });

  it("starts from the loading snapshot before the first read", () => {
    expect(bind().status()).toBe("loading");
  });

  it("throws outside a component", () => {
    expect(() => {
      bindResource("useThing", sessionStore, { projectId: "proj-1" });
    }).toThrow(/useThing\(\)/);
  });
});
