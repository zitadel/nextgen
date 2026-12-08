import { it } from "@zitadel/api-mock/vitest-browser";
import type { GetMyUser200 } from "@zitadel/api/generated/model";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { HttpResponse, http } from "msw";
import { mount, unmount } from "svelte";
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
  useMyProjects,
} from "../../../lib/index.js";
import ProfileHarness from "./ProfileHarness.svelte";

configureZitadel({ projectId: "svelte-me", proxyPath: "/__nextgen" });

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
  useMyProjects,
};

const status = (host: HTMLElement): string => {
  return host.querySelector("[data-status]")?.textContent ?? "";
};

const name = (host: HTMLElement): string => {
  return host.querySelector("[data-name]")?.textContent ?? "";
};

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
    const host = document.createElement("div");
    document.body.appendChild(host);

    const app = mount(ProfileHarness, { target: host, props: {} });

    await expect.poll(() => status(host)).toBe("loading");
    release();
    await expect.poll(() => name(host)).toBe("Ada Lovelace");
    unmount(app);
    host.remove();
  });

  it("renders the error and drops the profile when the API answers 401", async ({ worker }) => {
    worker.use(
      http.get("*/users/me", () => {
        return HttpResponse.json(PROFILE);
      }),
    );
    const host = document.createElement("div");
    document.body.appendChild(host);
    const app = mount(ProfileHarness, { target: host, props: {} });
    await expect.poll(() => name(host)).toBe("Ada Lovelace");

    worker.use(
      http.get("*/users/me", () => {
        return HttpResponse.json(
          { code: "auth.unauthorized", message: "no session cookie" },
          { status: 401 },
        );
      }),
    );
    host.querySelector("button")?.click();

    await expect.poll(() => status(host)).toBe("error");
    expect(name(host)).toBe("none");
    unmount(app);
    host.remove();
  });
});
