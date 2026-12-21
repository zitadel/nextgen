import { it as mockIt } from "@zitadel/api-mock/vitest-browser";
import { sessionStore } from "@zitadel/sdk-core/session";
import { commands } from "vitest/browser";
import { ApplicationRef, Component } from "@angular/core";
import { TestBed } from "@angular/core/testing";
import { render, screen, waitFor } from "@testing-library/angular";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { describe, expect } from "vitest";

import { injectUser, ZitadelUserService, type ZitadelUserResult } from "../../../public-api";

const PROJECT_ID = "angular-user";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

@Component({
  selector: "test-status",
  template: `<span data-testid="status">{{ user.status() }}</span>`,
})
class Status {
  protected readonly user: ZitadelUserResult = injectUser();
}

@Component({
  selector: "test-name",
  template: `<span data-testid="name">{{ user.user()?.display ?? "none" }}</span>`,
})
class Name {
  protected readonly user: ZitadelUserResult = injectUser();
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

describe("injectUser()", () => {
  it("renders the signed-out status the mock answers", async () => {
    applySession(null);
    await sessionStore().refresh();
    const { fixture } = await render(Status);

    await waitFor(() => {
      fixture.detectChanges();
      expect(screen.getByTestId("status").textContent).toBe("unauthenticated");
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
    const first = TestBed.runInInjectionContext(() => injectUser());
    const second = TestBed.runInInjectionContext(() => injectUser());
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

  it("shares its signals with ZitadelUserService in an environment injection context", () => {
    const service = TestBed.inject(ZitadelUserService);
    const hook = TestBed.runInInjectionContext(() => injectUser());

    expect(hook.user).toBe(service.user);
  });

  it("renders the loading status on the server", async () => {
    const html = await commands.renderServer("<user-bind-harness />");

    expect(html).toContain("loading");
  });
});
