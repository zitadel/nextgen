import { applySession } from "@zitadel/api-mock";
import { it as mockIt } from "@zitadel/api-mock/vitest-browser";
import {
  Component,
  ErrorHandler,
  inject,
  PendingTasks,
  provideEnvironmentInitializer,
} from "@angular/core";
import { TestBed } from "@angular/core/testing";
import { provideLocationMocks } from "@angular/common/testing";
import { bootstrapApplication, provideClientHydration } from "@angular/platform-browser";
import { provideRouter, withEnabledBlockingInitialNavigation } from "@angular/router";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore, userStore } from "@zitadel/sdk-core/session";
import { commands } from "vitest/browser";
import { describe, expect, vi } from "vitest";

import { SharedResources } from "../../../lib/hooks/shared-resources";
import { ServiceHarness, ServiceSwitchHarness } from "./bind-harness.component";
import { FIRST_STATUSES, ROUTED, RoutedRoot } from "./routed-harness.component";

const PROJECT_ID = "angular-shared";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

@Component({
  selector: "app-root",
  imports: [ServiceHarness],
  template: `<service-harness />`,
})
class Root {}

@Component({
  selector: "app-root",
  imports: [ServiceSwitchHarness],
  template: `<service-switch-harness />`,
})
class SwitchRoot {}

/**
 * `it` with the page holding what Angular's server renderer wrote, ready to hydrate.
 */
const it = mockIt.extend<{ serverRendered: Element | null }>({
  serverRendered: async ({ task: _task }, use) => {
    const rendered = new DOMParser().parseFromString(
      await commands.renderServer("<service-harness />"),
      "text/html",
    );
    document.body.replaceChildren(...rendered.body.childNodes);
    await use(document.body.querySelector("service-harness span"));
    document.body.replaceChildren();
  },
});

function status(): string | null | undefined {
  return document.body.querySelector("service-harness span")?.textContent;
}

describe("SharedResources", () => {
  it("returns one binding per store", () => {
    const shared = TestBed.inject(SharedResources);

    expect(shared.bind(sessionStore())).toBe(shared.bind(sessionStore()));
    expect(shared.bind(userStore())).not.toBe(shared.bind(sessionStore()));
  });

  it("shows a cached answer at once in a client-rendered application", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();

    expect(TestBed.inject(SharedResources).bind(sessionStore()).status()).toBe("authenticated");
  });

  it("holds the store's answer while a server-rendered application hydrates", async ({
    serverRendered,
  }) => {
    expect(serverRendered?.textContent).toBe("loading");
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    const beforeRender: string[] = [];

    const appRef = await bootstrapApplication(Root, {
      providers: [
        provideClientHydration(),
        provideEnvironmentInitializer(() => {
          beforeRender.push(inject(SharedResources).bind(sessionStore()).status());
        }),
      ],
    });

    try {
      expect(beforeRender).toEqual(["authenticated"]);
      await vi.waitFor(() => {
        expect(status()).toBe("authenticated");
      });
      expect(document.body.querySelector("service-harness span")).toBe(serverRendered);
    } finally {
      appRef.destroy();
    }
  });

  it("hydrates a @switch whose branch differs from the server's, leaving only the client's", async () => {
    const rendered = new DOMParser().parseFromString(
      await commands.renderServer("<service-switch-harness />"),
      "text/html",
    );
    document.body.replaceChildren(...rendered.body.childNodes);
    const harness = () => {
      return document.body.querySelector("service-switch-harness");
    };
    expect(harness()?.textContent?.trim()).toBe("loading");
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    const errors: unknown[] = [];

    const appRef = await bootstrapApplication(SwitchRoot, {
      providers: [
        provideClientHydration(),
        {
          provide: ErrorHandler,
          useValue: {
            handleError: (error: unknown) => {
              errors.push(error);
            },
          },
        },
      ],
    });

    try {
      await appRef.whenStable();
      await vi.waitFor(() => {
        expect(harness()?.children).toHaveLength(1);
        expect(harness()?.textContent?.trim()).toBe("Profile");
      });
      expect(errors).toEqual([]);
    } finally {
      appRef.destroy();
      document.body.replaceChildren();
    }
  });

  it("follows the store in a server-rendered application that never becomes stable", async ({
    serverRendered,
  }) => {
    expect(serverRendered?.textContent).toBe("loading");
    applySession(SIGNED_IN);
    await sessionStore().refresh();

    const appRef = await bootstrapApplication(Root, {
      providers: [
        provideClientHydration(),
        provideEnvironmentInitializer(() => {
          inject(PendingTasks).add();
        }),
      ],
    });

    await vi.waitFor(
      () => {
        expect(status()).toBe("authenticated");
      },
      { timeout: 5_000 },
    );
    appRef.destroy();
  });

  it("shows a cached answer at once for a binding made after a server-rendered application rendered", async ({
    serverRendered,
  }) => {
    expect(serverRendered?.textContent).toBe("loading");
    applySession(SIGNED_IN);
    await sessionStore().refresh();

    const appRef = await bootstrapApplication(Root, { providers: [provideClientHydration()] });
    await vi.waitFor(() => {
      expect(status()).toBe("authenticated");
    });

    expect(appRef.injector.get(SharedResources).bind(userStore()).status()).toBe("authenticated");
    appRef.destroy();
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

  it("stops following the store when the application is destroyed", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    const bound = TestBed.inject(SharedResources).bind(sessionStore());

    TestBed.resetTestingModule();
    applySession(null);
    await sessionStore().refresh();

    expect(bound.status()).toBe("authenticated");
  });
});
