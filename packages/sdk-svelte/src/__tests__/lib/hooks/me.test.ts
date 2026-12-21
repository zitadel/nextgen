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
} from "../../../lib/index.js";
import ActionsHarness from "./ActionsHarness.svelte";
import ConsentsHarness from "./ConsentsHarness.svelte";
import ProfileHarness from "./ProfileHarness.svelte";

configureZitadel({ projectId: "svelte-me", proxyPath: "/__nextgen" });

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

const status = (host: HTMLElement): string => {
  return host.querySelector("[data-status]")?.textContent ?? "";
};

const id = (host: HTMLElement): string => {
  return host.querySelector("[data-id]")?.textContent ?? "";
};

const text = (host: HTMLElement, selector: string): string => {
  return host.querySelector(selector)?.textContent ?? "";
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
    await expect.poll(() => id(host)).toBe("ada-lovelace");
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
    await expect.poll(() => id(host)).toBe("ada-lovelace");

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
    expect(id(host)).toBe("none");
    unmount(app);
    host.remove();
  });
});

describe("self-scoped resource hooks with actions", () => {
  it("useMyConsents returns remove() next to refresh", ({ worker }) => {
    worker.use(http.get("*/users/me/consents", () => HttpResponse.json({ consents: [] })));
    const host = document.createElement("div");
    document.body.appendChild(host);
    const app = mount(ActionsHarness, { target: host, props: {} });

    expect(text(host, "[data-consents-refresh]")).toBe("function");
    expect(text(host, "[data-consents-remove]")).toBe("function");
    unmount(app);
    host.remove();
  });

  it("useMyPasskeys returns rename() and remove()", ({ worker }) => {
    worker.use(http.get("*/users/me/passkeys", () => HttpResponse.json({ passkeys: [] })));
    const host = document.createElement("div");
    document.body.appendChild(host);
    const app = mount(ActionsHarness, { target: host, props: {} });
    expect(text(host, "[data-passkeys-rename]")).toBe("function");
    expect(text(host, "[data-passkeys-remove]")).toBe("function");
    unmount(app);
    host.remove();
  });

  it("useMySessions returns signOut()", ({ worker }) => {
    worker.use(http.get("*/users/me/sessions", () => HttpResponse.json({ sessions: [] })));
    const host = document.createElement("div");
    document.body.appendChild(host);
    const app = mount(ActionsHarness, { target: host, props: {} });

    expect(text(host, "[data-sessions-sign-out]")).toBe("function");
    unmount(app);
    host.remove();
  });

  it("useMyProfile returns update()", ({ worker }) => {
    worker.use(http.get("*/users/me", () => HttpResponse.json(PROFILE)));
    const host = document.createElement("div");
    document.body.appendChild(host);
    const app = mount(ActionsHarness, { target: host, props: {} });

    expect(text(host, "[data-profile-update]")).toBe("function");
    unmount(app);
    host.remove();
  });

  it("useMyAccessTokens returns remove()", ({ worker }) => {
    worker.use(
      http.get("*/platform/users/me/personal_access_tokens", () =>
        HttpResponse.json({ personal_access_tokens: [] }),
      ),
    );
    const host = document.createElement("div");
    document.body.appendChild(host);
    const app = mount(ActionsHarness, { target: host, props: {} });

    expect(text(host, "[data-tokens-remove]")).toBe("function");
    unmount(app);
    host.remove();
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
    const host = document.createElement("div");
    document.body.appendChild(host);
    const app = mount(ConsentsHarness, { target: host, props: {} });
    await expect.poll(() => text(host, "[data-count]")).toBe("0");

    const before = reads;
    host.querySelector("button")?.click();

    await expect.poll(() => reads).toBe(before + 1);
    unmount(app);
    host.remove();
  });
});
