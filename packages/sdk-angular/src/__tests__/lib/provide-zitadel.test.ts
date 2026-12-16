import { it as mockIt } from "@zitadel/api-mock/vitest-browser";
import { getZitadelConfig } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import { Component, Injector } from "@angular/core";
import { createApplication } from "@angular/platform-browser";
import { TestBed } from "@angular/core/testing";
import { provideRouter, Router, withEnabledBlockingInitialNavigation } from "@angular/router";
import { render, screen, waitFor } from "@testing-library/angular";
import { applySession } from "@zitadel/api-mock";
import { _resetConfigForTesting } from "@zitadel/api/config";
import { describe, expect } from "vitest";

import { injectSession, type ZitadelSessionResult, provideZitadel } from "../../public-api";

const PROJECT_ID = "angular-provide-zitadel";

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

@Component({
  selector: "test-provided-name",
  template: `<span data-testid="name">{{ session.session()?.display ?? "none" }}</span>`,
})
class ProvidedName {
  protected readonly session: ZitadelSessionResult = injectSession();
}

@Component({ selector: "test-empty-route", template: "" })
class EmptyRoute {}

/**
 * `it` that clears the registered project before each test and resets the TestBed module after it, so no test sees another's registration.
 */
const it = mockIt.extend<{ resetTestBed: undefined }>({
  resetTestBed: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
    async ({}, use) => {
      _resetConfigForTesting();
      await use(undefined);
      TestBed.resetTestingModule();
    },
    { auto: true },
  ],
});

describe("provideZitadel()", () => {
  it("registers the project when the application injector is created", async () => {
    TestBed.configureTestingModule({ providers: [provideZitadel({ projectId: PROJECT_ID })] });
    TestBed.inject(Injector);

    expect(getZitadelConfig()?.projectId).toBe(PROJECT_ID);
  });

  it("lets injectSession read the project without an option", async () => {
    TestBed.configureTestingModule({ providers: [provideZitadel({ projectId: PROJECT_ID })] });
    applySession(SIGNED_IN);
    await render(ProvidedName);
    await sessionStore().refresh();

    await waitFor(() => {
      expect(screen.getByTestId("name").textContent).toBe("Bob");
    });
  });
  it("registers the project before a blocking first navigation that is listed after the router", async () => {
    let seenAtFirstNavigation: string | undefined;
    let ranFirstNavigation = false;
    const app = await createApplication({
      providers: [
        provideRouter(
          [
            {
              path: "",
              canActivate: [
                () => {
                  ranFirstNavigation = true;
                  seenAtFirstNavigation = getZitadelConfig()?.projectId;
                  return true;
                },
              ],
              component: EmptyRoute,
            },
          ],
          withEnabledBlockingInitialNavigation(),
        ),
        provideZitadel({ projectId: PROJECT_ID }),
      ],
    });
    const url = app.injector.get(Router).url;
    app.destroy();

    expect(url).toBe("/");
    expect(ranFirstNavigation).toBe(true);
    expect(seenAtFirstNavigation).toBe(PROJECT_ID);
  });
});
