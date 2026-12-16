import {
  createEnvironmentInjector,
  EnvironmentInjector,
  runInInjectionContext,
} from "@angular/core";
import { TestBed } from "@angular/core/testing";
import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { createSessionStore, sessionStore } from "@zitadel/sdk-core/session";
import { describe, expect, vi } from "vitest";

import { injectUser, ZITADEL_SESSION_STORE, ZitadelUserService } from "../../public-api";

const PROJECT_ID = "angular-user-service";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

describe("ZitadelUserService", () => {
  it("holds the signed-in user once settled() resolves", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    const service = TestBed.inject(ZitadelUserService);

    await service.settled();

    expect(service.status()).toBe("authenticated");
    expect(service.user()?.display).toBe("Bob");
    expect(service.error()).toBeNull();
    expect(service.isRefreshing()).toBe(false);
  });

  it("refresh() resolves with the user snapshot and updates the signals", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    const service = TestBed.inject(ZitadelUserService);
    applySession(null);

    await expect(service.refresh()).resolves.toMatchObject({
      status: "unauthenticated",
      user: null,
    });
    expect(service.user()).toBeNull();
  });

  it("is the user of the store the application provides for ZITADEL_SESSION_STORE", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    TestBed.configureTestingModule({
      providers: [
        {
          provide: ZITADEL_SESSION_STORE,
          useFactory: () => {
            return createSessionStore({
              config: () => {
                return { projectId: "angular-user-service-other", proxyPath: "/__nextgen" };
              },
              events: new EventTarget(),
            });
          },
        },
      ],
    });
    const service = TestBed.inject(ZitadelUserService);

    await expect(service.settled()).resolves.toMatchObject({
      status: "unauthenticated",
      user: null,
    });
  });

  it("gives injectUser() the user of a session store provided below the root", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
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

    const user = runInInjectionContext(injector, () => injectUser());

    await vi.waitFor(() => {
      expect(user.status()).toBe("error");
    });
    injector.destroy();
  });

  it("shares its signals with injectUser() in an environment injection context", () => {
    const service = TestBed.inject(ZitadelUserService);
    const hook = TestBed.runInInjectionContext(() => injectUser());

    expect(hook.user).toBe(service.user);
  });
});
