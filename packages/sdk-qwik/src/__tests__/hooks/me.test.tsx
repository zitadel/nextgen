import { it as mockIt } from "@zitadel/api-mock/vitest-browser";
import { createSignal, render, type Signal } from "@qwik.dev/core";
import type { GetMyUser200 } from "@zitadel/api/generated/model";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { HttpResponse, http } from "msw";
import { describe, expect } from "vitest";

import {
  useMyProfile,
  useMyUserSchema,
  useMySessionDetails,
  useMySessions,
  useMyPasskeys,
  useMyIdentityLinks,
  useMyConsents,
  useMyPasswordState,
  useMyAccessTokens,
  useMyTeams,
} from "../../index";
import { ActionsHarness } from "./actions-harness";
import { ConsentsHarness } from "./consents-harness";
import { ProfileHarness } from "./profile-harness";

configureZitadel({ projectId: "qwik-me", proxyPath: "/__nextgen" });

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
  useMyProfile,
  useMyUserSchema,
  useMySessionDetails,
  useMySessions,
  useMyPasskeys,
  useMyIdentityLinks,
  useMyConsents,
  useMyPasswordState,
  useMyAccessTokens,
  useMyTeams,
};

type RenderPage = Awaited<ReturnType<typeof render>>;

const pages: RenderPage[] = [];

async function mount(refreshes?: Signal<number>): Promise<HTMLElement> {
  const host = document.createElement("div");
  document.body.appendChild(host);
  pages.push(await render(host, <ProfileHarness refreshes={refreshes} />));
  return host;
}

const status = (host: HTMLElement): string => {
  return host.querySelector("[data-status]")?.textContent ?? "";
};

const id = (host: HTMLElement): string => {
  return host.querySelector("[data-id]")?.textContent ?? "";
};

const text = (host: HTMLElement, selector: string): string => {
  return host.querySelector(selector)?.textContent ?? "";
};

/**
 * Renders the actions harness into a new host and returns the host.
 *
 * @returns The host the actions harness rendered into.
 */
async function mountActions(): Promise<HTMLElement> {
  const host = document.createElement("div");
  document.body.appendChild(host);
  pages.push(await render(host, <ActionsHarness />));
  return host;
}

/**
 * `it` that removes the pages a test rendered once it ends, so no test sees another's pages.
 */
const it = mockIt.extend<{ removePages: undefined }>({
  removePages: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
    async ({}, use) => {
      await use(undefined);
      for (const page of pages.splice(0)) {
        page.cleanup();
      }
      document.body.replaceChildren();
    },
    { auto: true },
  ],
});

describe("self-scoped resource hooks", () => {
  it.each(Object.entries(HOOKS))("exports %s as a function", (_name, hook) => {
    expect(typeof hook).toBe("function");
  });
});

describe("useMyProfile()", () => {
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

    const host = await mount();

    await expect.poll(() => status(host)).toBe("loading");
    release();
    await expect.poll(() => id(host)).toBe("ada-lovelace");
  });

  it("renders the error and drops the profile when the API answers 401", async ({ worker }) => {
    worker.use(
      http.get("*/users/me", () => {
        return HttpResponse.json(PROFILE);
      }),
    );
    const refreshes = createSignal(0);
    const host = await mount(refreshes);
    await expect.poll(() => id(host)).toBe("ada-lovelace");

    worker.use(
      http.get("*/users/me", () => {
        return HttpResponse.json(
          { code: "auth.unauthorized", message: "no session cookie" },
          { status: 401 },
        );
      }),
    );
    refreshes.value = 1;

    await expect.poll(() => status(host)).toBe("error");
    expect(id(host)).toBe("none");
  });
});

describe("self-scoped resource hooks with actions", () => {
  it("useMyConsents returns remove() next to refresh", async ({ worker }) => {
    worker.use(http.get("*/users/me/consents", () => HttpResponse.json({ consents: [] })));
    const host = await mountActions();

    await expect.poll(() => text(host, "[data-consents-refresh]")).toBe("function");
    expect(text(host, "[data-consents-remove]")).toBe("function");
  });

  it("useMyPasskeys returns rename() and remove()", async ({ worker }) => {
    worker.use(http.get("*/users/me/passkeys", () => HttpResponse.json({ passkeys: [] })));
    const host = await mountActions();
    expect(text(host, "[data-passkeys-rename]")).toBe("function");
    expect(text(host, "[data-passkeys-remove]")).toBe("function");
  });

  it("useMySessions returns signOut()", async ({ worker }) => {
    worker.use(http.get("*/users/me/sessions", () => HttpResponse.json({ sessions: [] })));
    const host = await mountActions();

    await expect.poll(() => text(host, "[data-sessions-sign-out]")).toBe("function");
  });

  it("useMyProfile returns update()", async ({ worker }) => {
    worker.use(http.get("*/users/me", () => HttpResponse.json(PROFILE)));
    const host = await mountActions();

    await expect.poll(() => text(host, "[data-profile-update]")).toBe("function");
  });

  it("useMyAccessTokens returns remove()", async ({ worker }) => {
    worker.use(
      http.get("*/platform/users/me/personal_access_tokens", () =>
        HttpResponse.json({ personal_access_tokens: [] }),
      ),
    );
    const host = await mountActions();

    await expect.poll(() => text(host, "[data-tokens-remove]")).toBe("function");
  });

  it("useMyConsents remove() reads the list again", async ({ worker }) => {
    let reads = 0;
    worker.use(
      http.get("*/sessions/me/csrf", () => HttpResponse.json({ csrf_token: "csrf-1" })),
      http.get("*/users/me/consents", () => {
        reads += 1;
        return HttpResponse.json({ consents: [] });
      }),
      http.delete("*/users/me/consents/:id", () => new HttpResponse(null, { status: 204 })),
    );
    const removals = createSignal(0);
    const host = document.createElement("div");
    document.body.appendChild(host);
    pages.push(await render(host, <ConsentsHarness removals={removals} />));
    await expect.poll(() => text(host, "[data-count]")).toBe("0");

    const before = reads;
    removals.value = 1;

    await expect.poll(() => reads).toBe(before + 1);
  });
});
