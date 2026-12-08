import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";

import { FormSheet } from "@/components/form-sheet";
import { Button } from "@/components/ui/button";

describe("FormSheet", () => {
  it("starts each opening with a fresh form, so a cancelled draft does not come back", async () => {
    render(
      <FormSheet trigger={<Button>Add</Button>}>
        {() => (
          <label>
            Name
            <input />
          </label>
        )}
      </FormSheet>,
    );

    await userEvent.click(screen.getByRole("button", { name: "Add" }));
    await userEvent.type(await screen.findByRole("textbox", { name: "Name" }), "draft");
    await userEvent.keyboard("{Escape}");
    await userEvent.click(screen.getByRole("button", { name: "Add" }));

    expect(await screen.findByRole("textbox", { name: "Name" })).toHaveValue("");
  });
});
