import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";

import { server } from "@/test/msw";

import { ProjectCreateCommand } from "./project-create-command";

vi.mock("@/addon/analytics", () => ({ trackEvent: vi.fn() }));

/** The cells of a deployment with two, eu1 the platform's built-in one. */
const CELLS = [
  { id: "eu1", jurisdiction: "eu", platform: true },
  { id: "us1", jurisdiction: "us", platform: false },
];

/** Serves the deployment's cells. */
function withCells() {
  server.use(
    http.get("*/api/v1/platform/residencies", () => HttpResponse.json({ residencies: CELLS })),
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
    it("chooses no region for the person", async () => {
      withCells();
      render(<ProjectCreateCommand />);

      expect(await screen.findByRole("combobox", { name: "Region" })).toHaveTextContent(
        "Select a region",
      );
      expect(await shownCommand()).not.toContain("--residency");
    });

    it("says what the chosen region keeps and what the platform's does", async () => {
      withCells();
      const user = userEvent.setup();
      render(<ProjectCreateCommand />);
      await user.click(await screen.findByRole("combobox", { name: "Region" }));

      await user.click(await screen.findByRole("option", { name: "us1 (US)" }));

      expect(await screen.findByText("Project region, us1 (US)")).toBeInTheDocument();
      expect(screen.getByText("Platform region, eu1 (EU)")).toBeInTheDocument();
    });

    it("names one region when the platform's is the chosen one", async () => {
      withCells();
      const user = userEvent.setup();
      render(<ProjectCreateCommand />);
      await user.click(await screen.findByRole("combobox", { name: "Region" }));

      await user.click(await screen.findByRole("option", { name: "eu1 (EU)" }));

      expect(await screen.findByText("Region, eu1 (EU)")).toBeInTheDocument();
      expect(screen.queryByText(/^(Project|Platform) region/)).not.toBeInTheDocument();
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
