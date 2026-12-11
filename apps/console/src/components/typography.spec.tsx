import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { SECONDARY_LINK } from "./typography";

describe("SECONDARY_LINK", () => {
  it("is muted at rest, foreground on hover, never underlined, and shows focus", () => {
    // jsdom loads no Tailwind stylesheet, so the utilities are the contract.
    render(
      <a href="/" className={SECONDARY_LINK}>
        Schema
      </a>,
    );
    const link = screen.getByText("Schema");
    expect(link).toHaveClass("text-muted-foreground", "hover:text-foreground");
    expect(link.className).toMatch(/focus-visible:ring/);
    expect(link.className).not.toMatch(/underline/);
  });
});
