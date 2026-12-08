import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { describe, expect, it, vi } from "vitest";

import { trackEvent } from "@/addon/analytics";
import { server } from "@/test/msw";

import { NewProjectCard } from "./new-project-card";

vi.mock("@/addon/analytics", () => ({ trackEvent: vi.fn() }));

describe("NewProjectCard", () => {
  it("reports the setup command once it is on the clipboard", async () => {
    const user = userEvent.setup();
    render(<NewProjectCard />);

    await user.click(screen.getByRole("button", { name: "Copy the setup command" }));

    await waitFor(() =>
      expect(trackEvent).toHaveBeenCalledWith("copied_command", {
        page: "projects",
        snippet: "setup",
      }),
    );
    expect(await navigator.clipboard.readText()).toMatch(/^npx @zitadel\/cli@latest setup /);
  });

  it("names no residency where the server keeps every project where it runs", async () => {
    render(<NewProjectCard />);

    await waitFor(() => expect(screen.getByText(/setup/)).toBeInTheDocument());
    expect(screen.queryByText("Data residency")).not.toBeInTheDocument();
    expect(screen.getByText(/setup/).textContent).not.toContain("--residency");
  });

  it("names the residency the person picks where the server needs one", async () => {
    server.use(
      http.get("*/api/v1/platform/residencies", () =>
        HttpResponse.json({
          residencies: [
            { id: "eu", name: "Europe (EU + UK)", jurisdiction: "EU" },
            { id: "us", name: "United States", jurisdiction: "US" },
          ],
          required: true,
        }),
      ),
    );
    const user = userEvent.setup();
    render(<NewProjectCard />);

    await screen.findByText("Data residency");
    await user.click(screen.getByRole("combobox", { name: "Data residency" }));
    await user.click(await screen.findByRole("option", { name: "United States" }));

    expect(screen.getByText(/setup/).textContent).toMatch(/ --residency us$/);
  });
});
