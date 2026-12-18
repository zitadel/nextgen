import { provideLocationMocks } from "@angular/common/testing";
import { bootstrapApplication, provideClientHydration } from "@angular/platform-browser";
import { provideRouter, withEnabledBlockingInitialNavigation } from "@angular/router";
import { FIRST_STATUSES, ROUTED, RoutedRoot } from "./routed-harness.component";
import { it as mockIt } from "@zitadel/api-mock/vitest-browser";
import { createSessionStore, sessionStore } from "@zitadel/sdk-core/session";
import { commands } from "vitest/browser";
import {
  afterNextRender,
  ApplicationRef,
  Component,
  Injector,
  inject,
  runInInjectionContext,
  signal,
} from "@angular/core";
import { TestBed } from "@angular/core/testing";
import { render, screen, waitFor } from "@testing-library/angular";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { describe, expect, vi } from "vitest";

import {
  injectSession,
  ZITADEL_SESSION_STORE,
  ZitadelSessionService,
  type ZitadelSessionResult,
} from "../../../public-api";

const PROJECT_ID = "angular-session";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

@Component({
  selector: "test-status",
  template: `<span data-testid="status">{{ session.status() }}</span>`,
})
class Status {
  protected readonly session: ZitadelSessionResult = injectSession();
}

@Component({
  selector: "test-name",
  template: `<span data-testid="name">{{ session.session()?.display ?? "none" }}</span>`,
})
class Name {
  protected readonly session: ZitadelSessionResult = injectSession();
}

@Component({
  selector: "test-status-group",
  imports: [Status],
  template: `<test-status /><test-status /><test-status />`,
})
class StatusGroup {}

@Component({
  selector: "test-name-group",
  imports: [Name],
  template: `<test-name /><test-name /><test-name />`,
})
class NameGroup {}

@Component({
  selector: "test-late-status",
  template: `<span data-testid="late">{{ late()?.status() ?? "not called" }}</span>`,
})
class LateStatus {
  private readonly injector = inject(Injector);
  protected readonly late = signal<ZitadelSessionResult | null>(null);

  constructor() {
    afterNextRender(() => {
      this.late.set(
        runInInjectionContext(this.injector, () => {
          return injectSession();
        }),
      );
    });
  }
}

/**
 * `it` that tears down the components a test rendered once it ends, so no test sees another's.
 */
const it = mockIt.extend<{ resetTestBed: undefined }>({
  resetTestBed: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
    async ({}, use) => {
      await use(undefined);
      TestBed.resetTestingModule();
    },
    { auto: true },
  ],
});

describe("injectSession()", () => {
  it("renders the signed-out status the mock answers", async () => {
    applySession(null);
    await sessionStore().refresh();
    const { fixture } = await render(Status);

    await waitFor(() => {
      fixture.detectChanges();
      expect(screen.getByTestId("status").textContent).toBe("unauthenticated");
    });
  });

  it("shows the session when it is called after the component mounted", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    const { fixture } = await render(LateStatus);

    await waitFor(() => {
      fixture.detectChanges();
      expect(screen.getByTestId("late").textContent).toBe("authenticated");
    });
  });

  it("shows the same status in every component", async () => {
    applySession(null);
    await sessionStore().refresh();
    const { fixture } = await render(StatusGroup);

    await waitFor(() => {
      fixture.detectChanges();
      const statuses = fixture.nativeElement.querySelectorAll("[data-testid=status]");
      expect([...statuses].map((el: Element) => el.textContent)).toEqual([
        "unauthenticated",
        "unauthenticated",
        "unauthenticated",
      ]);
    });
  });

  it("refresh() updates every component and resolves with the new snapshot", async () => {
    applySession(null);
    await sessionStore().refresh();
    const first = TestBed.runInInjectionContext(() => injectSession());
    const second = TestBed.runInInjectionContext(() => injectSession());
    await waitFor(() => {
      TestBed.inject(ApplicationRef).tick();
      expect(second.status()).toBe("unauthenticated");
    });

    applySession(SIGNED_IN);
    const snapshot = await first.refresh();

    expect(snapshot).toMatchObject({ status: "authenticated" });
    TestBed.inject(ApplicationRef).tick();
    expect(first.status()).toBe("authenticated");
    expect(second.status()).toBe("authenticated");
  });

  it("shows the signed-in user the mock answers", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();

    const { fixture } = await render(Name);

    await waitFor(() => {
      fixture.detectChanges();
      expect(screen.getByTestId("name").textContent).toBe("Bob");
    });
  });

  it("shows the signed-in user in every component", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();

    const { fixture } = await render(NameGroup);

    await waitFor(() => {
      fixture.detectChanges();
      const names = fixture.nativeElement.querySelectorAll("[data-testid=name]");
      expect([...names].map((el: Element) => el.textContent)).toEqual(["Bob", "Bob", "Bob"]);
    });
  });

  it("shares its signals with ZitadelSessionService in an environment injection context", () => {
    const service = TestBed.inject(ZitadelSessionService);
    const hook = TestBed.runInInjectionContext(() => injectSession());

    expect(hook.status).toBe(service.status);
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
                return null;
              },
              events: new EventTarget(),
            });
          },
        },
      ],
    });
    const { fixture } = await render(Status);

    await waitFor(() => {
      fixture.detectChanges();
      expect(screen.getByTestId("status").textContent).toBe("error");
    });
  });

  it.for([
    { navigation: "non-blocking", features: [] },
    { navigation: "blocking", features: [withEnabledBlockingInitialNavigation()] },
  ])(
    "leaves injectSession() at loading in a page that a $navigation initial navigation hydrates",
    async ({ features }) => {
      const rendered = new DOMParser().parseFromString(
        await commands.renderRoutedServer(),
        "text/html",
      );
      document.body.replaceChildren(...rendered.body.childNodes);
      const serverRendered = document.body.querySelector("routed-harness span");
      expect(serverRendered?.textContent).toBe("loading");
      applySession(null);
      await sessionStore().refresh();
      const first: string[] = [];

      const appRef = await bootstrapApplication(RoutedRoot, {
        providers: [
          provideClientHydration(),
          provideLocationMocks(),
          provideRouter(ROUTED, ...features),
          {
            provide: FIRST_STATUSES,
            useValue: (value: string) => {
              first.push(value);
            },
          },
        ],
      });

      try {
        await vi.waitFor(() => {
          expect(document.body.querySelector("routed-harness span")?.textContent).toBe(
            "unauthenticated",
          );
        });
        expect(first).toEqual(["loading"]);
      } finally {
        appRef.destroy();
        document.body.replaceChildren();
      }
    },
  );

  it("renders the loading status on the server", async () => {
    const html = await commands.renderServer("<bind-harness />");

    expect(html).toContain("loading");
  });
});
