import { it } from "@zitadel/api-mock/vitest-browser";
import { fireEvent, render } from "@testing-library/vue";
import type { GetMyUser200 } from "@zitadel/api/generated/model";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { HttpResponse, http } from "msw";
import { describe, expect } from "vitest";
import { defineComponent, effectScope, h } from "vue";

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

configureZitadel({ projectId: "vue-me", proxyPath: "/__nextgen" });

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

const Profile = defineComponent({
  setup() {
    const { status, data, refresh } = useMyProfile();
    return () => {
      return h("div", [
        h("span", status.value),
        h("span", data.value?.id ?? "none"),
        h(
          "button",
          {
            type: "button",
            onClick: () => {
              void refresh();
            },
          },
          "Refresh",
        ),
      ]);
    };
  },
});

describe("self-scoped resource hooks", () => {
  it.each(Object.entries(HOOKS))("exports %s as a function", (_name, hook) => {
    expect(typeof hook).toBe("function");
  });
});

const Consents = defineComponent({
  setup() {
    const { data, remove } = useMyConsents();
    return () => {
      return h("div", [
        h("span", data.value ? String(data.value.consents.length) : "none"),
        h(
          "button",
          {
            type: "button",
            onClick: () => {
              void remove("consent-1");
            },
          },
          "Remove",
        ),
      ]);
    };
  },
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

    const { findByText, unmount } = render(Profile);

    expect(await findByText("loading")).toBeTruthy();
    release();
    expect(await findByText("ada-lovelace")).toBeTruthy();
    unmount();
  });

  it("renders the error and drops the profile when the API answers 401", async ({ worker }) => {
    worker.use(
      http.get("*/users/me", () => {
        return HttpResponse.json(PROFILE);
      }),
    );
    const { findByText, getByRole, queryByText, unmount } = render(Profile);
    expect(await findByText("ada-lovelace")).toBeTruthy();

    worker.use(
      http.get("*/users/me", () => {
        return HttpResponse.json(
          { code: "auth.unauthorized", message: "no session cookie" },
          { status: 401 },
        );
      }),
    );
    await fireEvent.click(getByRole("button", { name: "Refresh" }));

    expect(await findByText("error")).toBeTruthy();
    expect(queryByText("ada-lovelace")).toBeNull();
    unmount();
  });
});

describe("self-scoped action hooks", () => {
  it("useMyConsents returns remove() next to refresh", ({ worker }) => {
    worker.use(http.get("*/users/me/consents", () => HttpResponse.json({ consents: [] })));
    const scope = effectScope();
    const result = scope.run(() => useMyConsents());

    expect(typeof result?.remove).toBe("function");
    expect(typeof result?.refresh).toBe("function");
    scope.stop();
  });

  it("useMyPasskeys returns rename() and remove()", ({ worker }) => {
    worker.use(http.get("*/users/me/passkeys", () => HttpResponse.json({ passkeys: [] })));
    const scope = effectScope();
    const result = scope.run(() => useMyPasskeys());
    expect(typeof result?.rename).toBe("function");
    expect(typeof result?.remove).toBe("function");
    scope.stop();
  });

  it("useMySessions returns signOut()", ({ worker }) => {
    worker.use(http.get("*/users/me/sessions", () => HttpResponse.json({ sessions: [] })));
    const scope = effectScope();
    const result = scope.run(() => useMySessions());

    expect(typeof result?.signOut).toBe("function");
    scope.stop();
  });

  it("useMyProfile returns update()", ({ worker }) => {
    worker.use(http.get("*/users/me", () => HttpResponse.json(PROFILE)));
    const scope = effectScope();
    const result = scope.run(() => useMyProfile());

    expect(typeof result?.update).toBe("function");
    scope.stop();
  });

  it("useMyAccessTokens returns remove()", ({ worker }) => {
    worker.use(
      http.get("*/platform/users/me/personal_access_tokens", () =>
        HttpResponse.json({ personal_access_tokens: [] }),
      ),
    );
    const scope = effectScope();
    const result = scope.run(() => useMyAccessTokens());

    expect(typeof result?.remove).toBe("function");
    scope.stop();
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
    const { findByText, getByRole, unmount } = render(Consents);
    expect(await findByText("0")).toBeTruthy();
    const before = reads;

    await fireEvent.click(getByRole("button", { name: "Remove" }));

    await expect.poll(() => reads).toBe(before + 1);
    unmount();
  });
});
