import { Component, EnvironmentInjector, runInInjectionContext } from "@angular/core";
import { TestBed } from "@angular/core/testing";
import { render, screen, waitFor } from "@testing-library/angular";
import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { _resetSessionStoresForTesting } from "@zitadel/sdk-core/session";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { injectUser, type ZitadelUserResult } from "../../public-api";

@Component({
  selector: "test-default-user",
  template: `<span data-testid="status">{{ user.status() }}</span>`,
})
class DefaultUser {
  protected readonly user: ZitadelUserResult = injectUser();
}

beforeEach(() => {
  _resetConfigForTesting();
  _resetSessionStoresForTesting();
});

afterEach(() => {
  _resetSessionStoresForTesting();
  _resetConfigForTesting();
});

describe("injectUser()", () => {
  it("reads the project configureZitadel() set up when it is called without options", async () => {
    applySession({ project_id: "proj-1", user_id: "user-1", user: { user_id: "user-1" } });
    configureZitadel({ projectId: "proj-1" });

    const { fixture } = await render(DefaultUser);

    await waitFor(() => {
      fixture.detectChanges();
      expect(screen.getByTestId("status").textContent).toBe("authenticated");
    });
  });

  it("returns a signal per user field and refresh", () => {
    const user = runInInjectionContext(TestBed.inject(EnvironmentInjector), () => {
      return injectUser({ projectId: "proj-1" });
    });

    expect(Object.keys(user).sort()).toEqual([
      "error",
      "isRefreshing",
      "refresh",
      "status",
      "user",
    ]);
  });
});
