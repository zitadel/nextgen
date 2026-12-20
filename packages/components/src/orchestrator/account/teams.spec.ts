import { http, HttpResponse } from "msw";
import { describe, expect, vi } from "vitest";

import { accountTest, found, shows } from "../__tests__/account-fixture.js";

/** One team the user belongs to. */
function team(id: string, name: string, role?: string) {
  return {
    id,
    name,
    membership_status: "active",
    personal: false,
    role,
    created_at: "2026-11-20T10:00:00Z",
    updated_at: "2026-11-20T10:00:00Z",
  };
}

describe("the teams section", () => {
  accountTest("lists each team with the role the user holds", async ({ api, mount }) => {
    api.use(
      http.get("*/users/me/teams", () => {
        return HttpResponse.json({ teams: [team("team_a", "Platform", "editor")] });
      }),
    );

    const element = mount("zitadel-my-teams");

    const row = await found(element, '[data-team="team_a"]');
    expect(row.textContent).toContain("Platform");
    expect(row.textContent).toContain("editor");
  });

  accountTest("shows the empty state when the user is in no team", async ({ api, mount }) => {
    api.use(
      http.get("*/users/me/teams", () => {
        return HttpResponse.json({ teams: [] });
      }),
    );

    const element = mount("zitadel-my-teams");

    await shows(element, ".account-empty, [part='empty']", "You are not in any team.");
  });

  accountTest("offers no action that leaves a team", async ({ api, mount }) => {
    api.use(
      http.get("*/users/me/teams", () => {
        return HttpResponse.json({ teams: [team("team_a", "Platform")] });
      }),
    );

    const element = mount("zitadel-my-teams");

    await found(element, '[data-team="team_a"]');
    await vi.waitFor(() => {
      expect(element.shadowRoot?.querySelector("[data-ask]")).toBeNull();
    });
  });
});
