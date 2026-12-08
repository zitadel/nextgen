import { it as mockIt } from "@zitadel/api-mock/vitest-browser";
import { Component } from "@angular/core";
import { TestBed } from "@angular/core/testing";
import { fireEvent, render, screen, waitFor } from "@testing-library/angular";
import type { GetMyUser200 } from "@zitadel/api/generated/model";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { HttpResponse, http } from "msw";
import { describe, expect } from "vitest";

import {
  injectMyProfile,
  injectMyUserSchema,
  injectMySessionDetails,
  injectMySessions,
  injectMyPasskeys,
  injectMyIdentityLinks,
  injectMyConsents,
  injectMyPasswordState,
  injectMyAccessTokens,
  injectMyTeams,
  injectMyProjects,
} from "../../../public-api";

configureZitadel({ projectId: "angular-me", proxyPath: "/__nextgen" });

const PROFILE: GetMyUser200 = {
  id: "user_ada",
  schema: "schema_person",
  attributes: { name: "Ada Lovelace" },
  metadata: {
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
    status: "active",
  },
  display: "Ada Lovelace",
};

const HOOKS = {
  injectMyProfile,
  injectMyUserSchema,
  injectMySessionDetails,
  injectMySessions,
  injectMyPasskeys,
  injectMyIdentityLinks,
  injectMyConsents,
  injectMyPasswordState,
  injectMyAccessTokens,
  injectMyTeams,
  injectMyProjects,
};

@Component({
  selector: "test-profile",
  template: `
    <span data-testid="status">{{ profile.status() }}</span>
    <span data-testid="name">{{ profile.data()?.display ?? "none" }}</span>
    <button type="button" (click)="profile.refresh()">Refresh</button>
  `,
})
class Profile {
  protected readonly profile = injectMyProfile();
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

describe("self-scoped hooks", () => {
  it.each(Object.entries(HOOKS))("exports %s as a function", (_name, hook) => {
    expect(typeof hook).toBe("function");
  });
});

describe("injectMyProfile()", () => {
  it("renders loading, then the profile the API answers", async ({ worker }) => {
    let release = (): void => {};
    const answered = new Promise<void>((resolve) => {
      release = resolve;
    });
    worker.use(
      http.get("*/users/me", async () => {
        await answered;
        return HttpResponse.json(PROFILE);
      }),
    );

    const { fixture } = await render(Profile);

    await waitFor(() => {
      fixture.detectChanges();
      expect(screen.getByTestId("status").textContent).toBe("loading");
    });
    release();
    await waitFor(() => {
      fixture.detectChanges();
      expect(screen.getByTestId("name").textContent).toBe("Ada Lovelace");
    });
  });

  it("renders the error and drops the profile when the API answers 401", async ({ worker }) => {
    worker.use(
      http.get("*/users/me", () => {
        return HttpResponse.json(PROFILE);
      }),
    );
    const { fixture } = await render(Profile);
    await waitFor(() => {
      fixture.detectChanges();
      expect(screen.getByTestId("name").textContent).toBe("Ada Lovelace");
    });

    worker.use(
      http.get("*/users/me", () => {
        return HttpResponse.json(
          { code: "auth.unauthorized", message: "no session cookie" },
          { status: 401 },
        );
      }),
    );
    fireEvent.click(screen.getByRole("button", { name: "Refresh" }));

    await waitFor(() => {
      fixture.detectChanges();
      expect(screen.getByTestId("status").textContent).toBe("error");
    });
    expect(screen.getByTestId("name").textContent).toBe("none");
  });
});
