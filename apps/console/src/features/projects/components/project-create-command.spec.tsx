import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";

import { server } from "@/test/msw";

import { ProjectCreateCommand } from "./project-create-command";

vi.mock("@/addon/analytics", () => ({ trackEvent: vi.fn() }));

/** The cells of a deployment with two, eu1 the platform's built-in one. */
const CELLS = [
  { id: "eu1", jurisdiction: "eu", default: true },
  { id: "us1", jurisdiction: "us", default: false },
];

/** Serves the deployment's cells, and the person's personal team with `teamDefault`. */
function withCells(teamDefault?: string) {
  server.use(
    http.get("*/api/v1/platform/residencies", () => HttpResponse.json({ residencies: CELLS })),
    http.get("*/api/v1/platform/users/me/teams", () =>
      HttpResponse.json({
        teams: [
          {
            id: "team_shared",
            name: "Shared",
            membership_status: "active",
            personal: false,
            created_at: "2026-01-01T00:00:00Z",
            updated_at: "2026-01-01T00:00:00Z",
          },
          {
            id: "team_mine",
            name: "Mine",
            membership_status: "active",
            personal: true,
            created_at: "2026-01-01T00:00:00Z",
            updated_at: "2026-01-01T00:00:00Z",
          },
        ],
      }),
    ),
    http.get("*/api/v1/platform/teams/team_mine", () =>
      HttpResponse.json({
        id: "team_mine",
        name: "Mine",
        status: "active",
        created_at: "2026-01-01T00:00:00Z",
        updated_at: "2026-01-01T00:00:00Z",
        ...(teamDefault ? { default_residency: teamDefault } : {}),
      }),
    ),
  );
}

/** The command the box shows, once the region read has settled. */
async function shownCommand(): Promise<string> {
  const code = await screen.findByText(/project create --origin/);
  return code.textContent ?? "";
}

describe("ProjectCreateCommand", () => {
  describe("on a deployment without cells", () => {
    it("offers no region", async () => {
      render(<ProjectCreateCommand />);

      await waitFor(() => expect(screen.getByText(/project create/)).toBeInTheDocument());
      expect(screen.queryByLabelText("Region")).not.toBeInTheDocument();
    });

    it("names no residency", async () => {
      render(<ProjectCreateCommand />);

      expect(await shownCommand()).not.toContain("--residency");
    });
  });

  describe("on a deployment with cells", () => {
    it("starts from the personal team's default region", async () => {
      withCells("us1");
      render(<ProjectCreateCommand />);

      await waitFor(() => expect(screen.getByRole("combobox", { name: "Region" })).toBeVisible());
      expect(await shownCommand()).toMatch(/ --residency us1$/);
    });

    it("starts from the platform's default cell when the team names none", async () => {
      withCells();
      render(<ProjectCreateCommand />);

      await waitFor(() =>
        expect(screen.getByRole("combobox", { name: "Region" })).toHaveTextContent("eu1 (EU)"),
      );
      expect(await shownCommand()).toMatch(/ --residency eu1$/);
    });

    it("says what the chosen region keeps and what the platform's does", async () => {
      withCells("us1");
      render(<ProjectCreateCommand />);

      expect(await screen.findByText("Project region, us1 (US)")).toBeInTheDocument();
      expect(screen.getByText("Platform region, eu1 (EU)")).toBeInTheDocument();
    });

    it("puts the chosen region in the command it copies", async () => {
      withCells();
      const user = userEvent.setup();
      render(<ProjectCreateCommand />);
      await user.click(await screen.findByRole("combobox", { name: "Region" }));

      await user.click(await screen.findByRole("option", { name: "us1 (US)" }));
      await user.click(screen.getByRole("button", { name: "Copy the project create command" }));

      await waitFor(async () =>
        expect(await navigator.clipboard.readText()).toMatch(/ --residency us1$/),
      );
    });
  });
});
