import { applySession } from "@zitadel/api-mock";
import { it as mockIt } from "@zitadel/api-mock/vitest-browser";
import {
  APP_INITIALIZER,
  Component,
  ErrorHandler,
  inject,
  PendingTasks,
  provideAppInitializer,
  provideEnvironmentInitializer,
} from "@angular/core";
import { TestBed } from "@angular/core/testing";
import { bootstrapApplication, provideClientHydration } from "@angular/platform-browser";
import { configureZitadel, ZITADEL_CONFIGURED_EVENT } from "@zitadel/sdk-core/config";
import { createSessionStore, sessionStore, userStore } from "@zitadel/sdk-core/session";
import { commands } from "vitest/browser";
import { describe, expect, vi } from "vitest";

import { SharedResources } from "../../../lib/hooks/shared-resources";
import { ZitadelSessionService } from "../../../lib/zitadel-session.service";
import { ServiceHarness, ServiceSwitchHarness } from "./bind-harness.component";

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

  it("does not read before an app initializer has configured the project", async () => {
    applySession(SIGNED_IN);
    let projectId: string | undefined;
    const events = new EventTarget();
    const store = createSessionStore({
      config: () => {
        return projectId ? { projectId, proxyPath: "/__nextgen" } : null;
      },
      events,
    });
    const duringStartup: string[] = [];
    document.body.replaceChildren(document.createElement("app-root"));

    const appRef = await bootstrapApplication(Root, {
      providers: [
        provideAppInitializer(async () => {
          const bound = inject(SharedResources).bind(store);
          await new Promise((resolve) => {
            setTimeout(resolve, 100);
          });
          duringStartup.push(bound.status());
          projectId = PROJECT_ID;
          events.dispatchEvent(new Event(ZITADEL_CONFIGURED_EVENT));
        }),
      ],
    });

    try {
      expect(duringStartup).toEqual(["error"]);
      const bound = appRef.injector.get(SharedResources).bind(store);
      await vi.waitFor(() => {
        expect(bound.status()).toBe("authenticated");
      });
    } finally {
      appRef.destroy();
      document.body.replaceChildren();
    }
  });

  it("waits for the project that an app initializer configures when a guard asks during startup", async () => {
    applySession(SIGNED_IN);
    let projectId: string | undefined;
    const events = new EventTarget();
    const store = createSessionStore({
      config: () => {
        return projectId ? { projectId, proxyPath: "/__nextgen" } : null;
      },
      events,
    });
    const answers: string[] = [];
    document.body.replaceChildren(document.createElement("app-root"));

    const appRef = await bootstrapApplication(Root, {
      providers: [
        provideAppInitializer(async () => {
          const snapshot = await inject(SharedResources).settled(store);
          answers.push(snapshot.status);
        }),
        provideAppInitializer(async () => {
          await new Promise((resolve) => {
            setTimeout(resolve, 100);
          });
          projectId = PROJECT_ID;
          events.dispatchEvent(new Event(ZITADEL_CONFIGURED_EVENT));
        }),
      ],
    });

    try {
      expect(answers).toEqual(["authenticated"]);
    } finally {
      appRef.destroy();
      document.body.replaceChildren();
    }
  });

  it("answers with the no_project error when the initializers finish without a project", async () => {
    const store = createSessionStore({
      config: () => {
        return null;
      },
      events: new EventTarget(),
    });
    const answers: string[] = [];
    document.body.replaceChildren(document.createElement("app-root"));

    const appRef = await bootstrapApplication(Root, {
      providers: [
        provideEnvironmentInitializer(() => {
          void inject(SharedResources)
            .settled(store)
            .then((snapshot) => {
              answers.push(snapshot.status);
            });
        }),
        provideAppInitializer(async () => {
          await new Promise((resolve) => {
            setTimeout(resolve, 100);
          });
        }),
      ],
    });

    try {
      await new Promise((resolve) => {
        setTimeout(resolve, 0);
      });
      expect(answers).toEqual(["error"]);
    } finally {
      appRef.destroy();
      document.body.replaceChildren();
    }
  });

  it("can be injected by the factory of an APP_INITIALIZER", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    const seen: string[] = [];
    document.body.replaceChildren(document.createElement("app-root"));

    const appRef = await bootstrapApplication(Root, {
      providers: [
        {
          provide: APP_INITIALIZER,
          multi: true,
          useFactory: () => {
            const session = inject(ZitadelSessionService);
            return () => {
              seen.push(session.status());
            };
          },
        },
      ],
    });

    try {
      expect(seen).toEqual(["authenticated"]);
    } finally {
      appRef.destroy();
      document.body.replaceChildren();
    }
  });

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
