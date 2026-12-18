import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { InvitationLoginUrlCard } from "./invitation-login-url-card";

vi.mock("@/api/zitadel", () => ({
  api: {
    updateProject: vi.fn(),
  },
}));

describe("InvitationLoginUrlCard", () => {
  it("resets a dirty draft when the selected project changes with the same stored URL", async () => {
    const user = userEvent.setup();
    const { rerender } = render(
      <InvitationLoginUrlCard projectId="proj_a" value={null} onSaved={vi.fn()} />,
    );

    const input = screen.getByLabelText("Login URL");
    await user.type(input, "https://app.example.com/login");
    expect(input).toHaveValue("https://app.example.com/login");
    expect(screen.getByRole("button", { name: "Save" })).toBeEnabled();

    rerender(<InvitationLoginUrlCard projectId="proj_b" value={null} onSaved={vi.fn()} />);

    expect(input).toHaveValue("");
    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
  });
});
