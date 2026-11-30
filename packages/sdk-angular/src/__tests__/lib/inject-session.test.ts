import {
  ApplicationRef,
  Component,
  EnvironmentInjector,
  inject,
  runInInjectionContext,
} from "@angular/core";
import { TestBed } from "@angular/core/testing";
import { render, screen, waitFor } from "@testing-library/angular";
import { applySession } from "@zitadel/api-mock";
import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { _resetSessionStoresForTesting, sessionStore } from "@zitadel/sdk-core/session";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { injectSession, type ZitadelSessionResult } from "../../public-api";

const BOB = {
  project_id: "proj-1",
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

@Component({
  selector: "test-status",
  template: `<span data-testid="status">{{ session.status() }}</span
    ><span data-testid="name">{{ session.session()?.display ?? "none" }}</span>`,
})
class Status {
  protected readonly session: ZitadelSessionResult = injectSession({
    project: configureZitadel({ projectId: "proj-1" }),
  });
}

beforeEach(() => {
  _resetConfigForTesting();
  _resetSessionStoresForTesting();
});

afterEach(() => {
  _resetConfigForTesting();
});

describe("injectSession()", () => {
  it("is loading in the first render, then signed out as the mock answers", async () => {
    const { fixture } = await render(Status);

    expect(screen.getByTestId("status").textContent).toBe("loading");
    await waitFor(() => {
      fixture.detectChanges();
      expect(screen.getByTestId("status").textContent).toBe("unauthenticated");
    });
  });

  it("shows the signed-in user the mock answers", async () => {
    applySession(BOB);

    const { fixture } = await render(Status);

    await waitFor(() => {
      fixture.detectChanges();
      expect(screen.getByTestId("status").textContent).toBe("authenticated");
    });
    expect(screen.getByTestId("name").textContent).toBe("Bob");
  });

  it("reads a session of another project as signed out", async () => {
    applySession({ ...BOB, project_id: "proj-other" });

    const { fixture } = await render(Status);

    await waitFor(() => {
      fixture.detectChanges();
      expect(screen.getByTestId("status").textContent).toBe("unauthenticated");
    });
    expect(screen.getByTestId("name").textContent).toBe("none");
  });

  it("refresh() resolves with the new snapshot and updates the signals", async () => {
    const project = configureZitadel({ projectId: "proj-1" });
    const result = TestBed.runInInjectionContext(() => injectSession({ project }));
    await waitFor(() => expect(result.status()).toBe("unauthenticated"));

    applySession(BOB);
    const snapshot = await result.refresh();

    expect(snapshot).toMatchObject({ status: "authenticated" });
    expect(result.status()).toBe("authenticated");
    expect(result.session()).toMatchObject({ userId: "user-1", display: "Bob" });
    expect(result.isRefreshing()).toBe(false);
    expect(result.error()).toBeNull();
  });

  it("stays loading until the first render, so the server markup and the first render match", () => {
    const project = configureZitadel({ projectId: "proj-1" });
    const result = TestBed.runInInjectionContext(() => injectSession({ project }));

    expect(result.status()).toBe("loading");
  });

  it("reports a missing project as an error, never as signed out", async () => {
    const result = TestBed.runInInjectionContext(() => injectSession());

    await waitFor(() => {
      TestBed.inject(ApplicationRef).tick();
      expect(result.status()).toBe("error");
    });
    expect(result.error()).toMatchObject({ code: "session.no_project" });
    expect(result.session()).toBeNull();
  });

  it("stops updating once its owner is destroyed", async () => {
    const project = configureZitadel({ projectId: "proj-1" });
    const injector = TestBed.inject(EnvironmentInjector);
    const child = runInInjectionContext(injector, () => inject(EnvironmentInjector));
    const result = runInInjectionContext(child, () => injectSession({ project }));
    await waitFor(() => expect(result.status()).toBe("unauthenticated"));

    TestBed.resetTestingModule();
    applySession(BOB);
    await sessionStore({ project }).refresh();

    expect(result.status()).toBe("unauthenticated");
  });
});
