import { ApplicationRef, Component, inject, provideZonelessChangeDetection } from "@angular/core";
import { TestBed } from "@angular/core/testing";
import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { createSessionStore, sessionStore } from "@zitadel/sdk-core/session";
import { commands } from "vitest/browser";
import { describe, expect, vi } from "vitest";

import { injectSession, ZITADEL_SESSION_STORE, ZitadelSessionService } from "../../public-api";

const PROJECT_ID = "angular-session-service";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

@Component({
  selector: "test-menu",
  template: `{{ session.status() }} {{ session.session()?.display ?? "nobody" }}`,
})
class Menu {
  protected readonly session = inject(ZitadelSessionService);
}

@Component({
  selector: "test-hook-menu",
  template: `{{ session.status() }}`,
})
class HookMenu {
  protected readonly session = injectSession();
}

describe("ZitadelSessionService", () => {
  it("is one instance for the application, without registration", () => {
    expect(TestBed.inject(ZitadelSessionService)).toBe(TestBed.inject(ZitadelSessionService));
  });

  it("holds the answer in its signals as soon as settled() resolves, outside a component", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    const service = TestBed.inject(ZitadelSessionService);

    await service.settled();

    expect(service.status()).toBe("authenticated");
    expect(service.session()?.display).toBe("Bob");
    expect(service.error()).toBeNull();
    expect(service.isRefreshing()).toBe(false);
  });

  it("refresh() resolves with the new snapshot and updates the signals", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    const service = TestBed.inject(ZitadelSessionService);
    applySession(null);

    await expect(service.refresh()).resolves.toMatchObject({ status: "unauthenticated" });
    expect(service.status()).toBe("unauthenticated");
    expect(service.session()).toBeNull();
  });

  it("shares its signals with injectSession() in an environment injection context", () => {
    const service = TestBed.inject(ZitadelSessionService);
    const hook = TestBed.runInInjectionContext(() => injectSession());

    expect(hook.status).toBe(service.status);
  });

  it("re-renders a zoneless component when the session changes", async () => {
    TestBed.configureTestingModule({ providers: [provideZonelessChangeDetection()] });
    applySession(null);
    await sessionStore().refresh();
    const fixture = TestBed.createComponent(Menu);
    TestBed.inject(ApplicationRef);
    fixture.autoDetectChanges();
    await vi.waitFor(() => {
      expect(fixture.nativeElement.textContent).toContain("unauthenticated nobody");
    });

    applySession(SIGNED_IN);
    await sessionStore().refresh();

    await vi.waitFor(() => {
      expect(fixture.nativeElement.textContent).toContain("authenticated Bob");
    });
  });

  it("reads the store the application provides for ZITADEL_SESSION_STORE", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    TestBed.configureTestingModule({
      providers: [
        {
          provide: ZITADEL_SESSION_STORE,
          useFactory: () => {
            return createSessionStore({
              config: () => {
                return { projectId: "angular-session-service-other", proxyPath: "/__nextgen" };
              },
              events: new EventTarget(),
            });
          },
        },
      ],
    });
    const service = TestBed.inject(ZitadelSessionService);

    await expect(service.settled()).resolves.toMatchObject({ status: "unauthenticated" });
    expect(service.status()).toBe("unauthenticated");
  });

  it("gives injectSession() in a component the provided store too", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    TestBed.configureTestingModule({
      providers: [
        {
          provide: ZITADEL_SESSION_STORE,
          useFactory: () => {
            return createSessionStore({
              config: () => {
                return null;
              },
              events: new EventTarget(),
            });
          },
        },
      ],
    });
    const fixture = TestBed.createComponent(HookMenu);
    fixture.autoDetectChanges();

    await vi.waitFor(() => {
      expect(fixture.nativeElement.textContent).toContain("error");
    });
  });

  it("renders loading on the server", async () => {
    const html = await commands.renderServer("<service-harness />");

    expect(html).toContain("loading");
  });
});
