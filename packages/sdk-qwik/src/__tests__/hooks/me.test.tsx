import { it as mockIt } from "@zitadel/api-mock/vitest-browser";
import { createSignal, render, type Signal } from "@qwik.dev/core";
import type { GetMyUser200 } from "@zitadel/api/generated/model";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { HttpResponse, http } from "msw";
import { describe, expect } from "vitest";

import {
  useMyAccessTokens,
  useMyConsents,
  useMyIdentityLinks,
  useMyPasskeys,
  useMyPasswordState,
  useMyProfile,
  useMyProjects,
  useMySessionDetails,
  useMySessions,
  useMyTeams,
  useMyUserSchema,
} from "../../index";
import { ProfileHarness } from "./profile-harness";

configureZitadel({ projectId: "qwik-me", proxyPath: "/__nextgen" });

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

const name = (host: HTMLElement): string => {
  return host.querySelector("[data-name]")?.textContent ?? "";
};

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
  it.each([
    ["useMyProfile", useMyProfile],
    ["useMyUserSchema", useMyUserSchema],
    ["useMySessionDetails", useMySessionDetails],
    ["useMySessions", useMySessions],
    ["useMyPasskeys", useMyPasskeys],
    ["useMyIdentityLinks", useMyIdentityLinks],
    ["useMyConsents", useMyConsents],
    ["useMyPasswordState", useMyPasswordState],
    ["useMyAccessTokens", useMyAccessTokens],
    ["useMyTeams", useMyTeams],
    ["useMyProjects", useMyProjects],
  ])("exports %s as a function", (_name, hook) => {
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
    await expect.poll(() => name(host)).toBe("Ada Lovelace");
  });

  it("renders the error and drops the profile when the API answers 401", async ({ worker }) => {
    worker.use(
      http.get("*/users/me", () => {
        return HttpResponse.json(PROFILE);
      }),
    );
    const refreshes = createSignal(0);
    const host = await mount(refreshes);
    await expect.poll(() => name(host)).toBe("Ada Lovelace");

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
    expect(name(host)).toBe("none");
  });
});
