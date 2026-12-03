import { it as mockIt } from "@zitadel/api-mock/vitest-browser";
import { sessionStore } from "@zitadel/sdk-core/session";
import { commands } from "vitest/browser";
import { ApplicationRef, Component } from "@angular/core";
import { TestBed } from "@angular/core/testing";
import { render, screen, waitFor } from "@testing-library/angular";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { describe, expect, vi } from "vitest";

import { injectSession, type ZitadelSessionResult } from "../../public-api";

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

/**
 * `it` that leaves the session store forgotten after each test, so the next test starts from loading.
 *
 * A test releases its subscribers on real timers, which starts the store's one-second hold there.
 * Holding and releasing the store again on fake timers starts the hold anew, and advancing past it
 * forgets the answer without waiting.
 */
const it = mockIt.extend<{ forgetSession: undefined }>({
  forgetSession: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
    async ({}, use) => {
      await use(undefined);
      vi.useFakeTimers();
      applySession(null);
      TestBed.resetTestingModule();
      const release = sessionStore().subscribe(() => {});
      release();
      await vi.advanceTimersByTimeAsync(1000);
      vi.useRealTimers();
    },
    { auto: true },
  ],
});

describe("injectSession()", () => {
  it("renders loading, then the signed-out status the mock answers", async () => {
    const { fixture } = await render(Status);

    expect(screen.getByTestId("status").textContent).toBe("loading");
    await waitFor(() => {
      fixture.detectChanges();
      expect(screen.getByTestId("status").textContent).toBe("unauthenticated");
    });
  });

  it("shows the same status in every component", async () => {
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

  it("renders loading, then the signed-in user the mock answers", async () => {
    applySession(SIGNED_IN);

    const { fixture } = await render(Name);

    await waitFor(() => {
      fixture.detectChanges();
      expect(screen.getByTestId("name").textContent).toBe("Bob");
    });
  });

  it("shows the signed-in user in every component", async () => {
    applySession(SIGNED_IN);

    const { fixture } = await render(NameGroup);

    await waitFor(() => {
      fixture.detectChanges();
      const names = fixture.nativeElement.querySelectorAll("[data-testid=name]");
      expect([...names].map((el: Element) => el.textContent)).toEqual(["Bob", "Bob", "Bob"]);
    });
  });

  it("renders the loading status on the server", async () => {
    const html = await commands.renderServer("<bind-harness />");

    expect(html).toContain("loading");
  });
});
