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
} from "../../../public-api";

configureZitadel({ projectId: "angular-me", proxyPath: "/__nextgen" });

const PROFILE: GetMyUser200 = {
  id: "ada-lovelace",
  schema: "schema_person",
  attributes: { name: "Ada Lovelace" },
  metadata: {
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
    status: "active",
  },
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
};

@Component({
  selector: "test-profile",
  template: `
    <span data-testid="status">{{ profile.status() }}</span>
    <span data-testid="id">{{ profile.data()?.id ?? "none" }}</span>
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

const CONSENT = {
  id: "consent-1",
  client_id: "client-1",
  scopes: ["openid"],
  declined_scopes: [],
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
  expires_at: "2027-01-01T00:00:00Z",
};

@Component({
  selector: "test-consents",
  template: `
    <span data-testid="count">{{ consents.data()?.consents?.length ?? "none" }}</span>
    <button type="button" (click)="consents.remove('consent-1')">Remove</button>
  `,
})
class Consents {
  protected readonly consents = injectMyConsents();
}

describe("self-scoped resource hooks", () => {
  it.each(Object.entries(HOOKS))("exports %s as a function", (_name, hook) => {
    expect(typeof hook).toBe("function");
  });
});

describe("self-scoped action hooks", () => {
  it("injectMyConsents returns remove() next to refresh", () => {
    const result = TestBed.runInInjectionContext(() => {
      return injectMyConsents();
    });

    expect(typeof result.remove).toBe("function");
    expect(typeof result.refresh).toBe("function");
  });

  it("injectMyPasskeys returns add(), rename() and remove()", () => {
    const result = TestBed.runInInjectionContext(() => {
      return injectMyPasskeys();
    });

    expect(typeof result.add).toBe("function");
    expect(typeof result.rename).toBe("function");
    expect(typeof result.remove).toBe("function");
  });

  it("injectMySessions returns signOut()", () => {
    const result = TestBed.runInInjectionContext(() => {
      return injectMySessions();
    });

    expect(typeof result.signOut).toBe("function");
  });

  it("injectMyProfile returns update()", () => {
    const result = TestBed.runInInjectionContext(() => {
      return injectMyProfile();
    });

    expect(typeof result.update).toBe("function");
  });

  it("injectMyAccessTokens returns remove()", () => {
    const result = TestBed.runInInjectionContext(() => {
      return injectMyAccessTokens();
    });

    expect(typeof result.remove).toBe("function");
  });

  it("injectMyConsents remove() reads the list again", async ({ worker }) => {
    let removed = false;
    worker.use(
      http.get("*/sessions/me/csrf", () => {
        return HttpResponse.json({ csrf_token: "csrf-1" });
      }),
      http.get("*/users/me/consents", () => {
        return HttpResponse.json({ consents: removed ? [] : [CONSENT] });
      }),
      http.delete("*/users/me/consents/:id", () => {
        removed = true;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const { fixture } = await render(Consents);
    await waitFor(() => {
      fixture.detectChanges();
      expect(screen.getByTestId("count").textContent).toBe("1");
    });

    fireEvent.click(screen.getByRole("button", { name: "Remove" }));

    await waitFor(() => {
      fixture.detectChanges();
      expect(screen.getByTestId("count").textContent).toBe("0");
    });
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
      expect(screen.getByTestId("id").textContent).toBe("ada-lovelace");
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
      expect(screen.getByTestId("id").textContent).toBe("ada-lovelace");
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
    expect(screen.getByTestId("id").textContent).toBe("none");
  });
});
