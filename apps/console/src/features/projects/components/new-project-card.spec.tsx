import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { trackEvent } from "@/addon/analytics";

import { NewProjectCard } from "./new-project-card";

vi.mock("@/addon/analytics", () => ({ trackEvent: vi.fn() }));

describe("NewProjectCard", () => {
  it("reports the project create command once it is on the clipboard", async () => {
    const user = userEvent.setup();
    render(<NewProjectCard />);

    await user.click(screen.getByRole("button", { name: "Copy the project create command" }));

    await waitFor(() =>
      expect(trackEvent).toHaveBeenCalledWith("copied_command", {
        page: "projects",
        snippet: "project_create",
      }),
    );
    expect(await navigator.clipboard.readText()).toMatch(
      /^npx @zitadel\/cli@latest project create --origin /,
    );
  });
});
