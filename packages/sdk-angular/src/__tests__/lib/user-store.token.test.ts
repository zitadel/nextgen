import {
  createEnvironmentInjector,
  EnvironmentInjector,
  runInInjectionContext,
} from "@angular/core";
import { TestBed } from "@angular/core/testing";
import { it } from "@zitadel/api-mock/vitest-browser";
import { createSessionStore, userStore } from "@zitadel/sdk-core/session";
import { describe, expect } from "vitest";

import { ZITADEL_SESSION_STORE } from "../../lib/session-store.token";
import { injectUserStore } from "../../lib/user-store.token";

describe("injectUserStore()", () => {
  it("is the page's user store when nothing is provided", () => {
    expect(TestBed.runInInjectionContext(() => injectUserStore())).toBe(userStore());
  });

  it("is the view of a session store provided below the root", async () => {
    const store = createSessionStore({
      config: () => {
        return null;
      },
      events: new EventTarget(),
    });
    const injector = createEnvironmentInjector(
      [{ provide: ZITADEL_SESSION_STORE, useValue: store }],
      TestBed.inject(EnvironmentInjector),
    );

    const user = runInInjectionContext(injector, () => injectUserStore());

    await expect(user.settled()).resolves.toMatchObject({ status: "error", user: null });
    injector.destroy();
  });
});
