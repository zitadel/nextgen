import { applySession } from "@zitadel/api-mock";
import { it as mockIt } from "@zitadel/api-mock/vitest-browser";
import { Component, inject, PendingTasks, provideEnvironmentInitializer } from "@angular/core";
import { TestBed } from "@angular/core/testing";
import { provideLocationMocks } from "@angular/common/testing";
import { bootstrapApplication, provideClientHydration } from "@angular/platform-browser";
import { provideRouter, withEnabledBlockingInitialNavigation } from "@angular/router";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore, userStore } from "@zitadel/sdk-core/session";
import { commands } from "vitest/browser";
import { describe, expect, vi } from "vitest";

import { SharedResources } from "../../../lib/hooks/shared-resources";
import { ServiceHarness } from "./bind-harness.component";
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

  it("shows loading until a server-rendered application has rendered", async ({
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

    expect(beforeRender).toEqual(["loading"]);
    await vi.waitFor(() => {
      expect(status()).toBe("authenticated");
    });
    expect(document.body.querySelector("service-harness span")).toBe(serverRendered);
    appRef.destroy();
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
