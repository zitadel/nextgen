import { it } from "@zitadel/api-mock/vitest-browser";
import { commands } from "vitest/browser";
import { ApplicationRef, Component } from "@angular/core";
import { TestBed } from "@angular/core/testing";
import { render, screen, waitFor } from "@testing-library/angular";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { afterEach, describe, expect, vi } from "vitest";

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
 * Destroys every component and waits out the store's one-second hold, so the next test starts from loading.
 */
afterEach(async () => {
  if (!vi.isFakeTimers()) {
    vi.useFakeTimers();
  }
  applySession(null);
  TestBed.resetTestingModule();
  await vi.advanceTimersByTimeAsync(1000);
  vi.useRealTimers();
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
