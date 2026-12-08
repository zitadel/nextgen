import { it } from "@zitadel/api-mock/vitest-browser";
import { fireEvent, render } from "@testing-library/vue";
import type { GetMyUser200 } from "@zitadel/api/generated/model";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { HttpResponse, http } from "msw";
import { describe, expect } from "vitest";
import { defineComponent, h } from "vue";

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
} from "../../index";

configureZitadel({ projectId: "vue-me", proxyPath: "/__nextgen" });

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

const Profile = defineComponent({
  setup() {
    const { status, data, refresh } = useMyProfile();
    return () => {
      return h("div", [
        h("span", status.value),
        h("span", data.value?.display ?? "none"),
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
  it.each(Object.entries(HOOKS))("%s is exported as a function", (_name, hook) => {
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

    const { findByText, unmount } = render(Profile);

    expect(await findByText("loading")).toBeTruthy();
    release();
    expect(await findByText("Ada Lovelace")).toBeTruthy();
    unmount();
  });

  it("renders the error and drops the profile when the API answers 401", async ({ worker }) => {
    worker.use(
      http.get("*/users/me", () => {
        return HttpResponse.json(PROFILE);
      }),
    );
    const { findByText, getByRole, queryByText, unmount } = render(Profile);
    expect(await findByText("Ada Lovelace")).toBeTruthy();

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
    expect(queryByText("Ada Lovelace")).toBeNull();
    unmount();
  });
});
