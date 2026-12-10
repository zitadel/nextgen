import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";

import { CopyableLink } from "./copyable-link";

const URL = "https://app.acme.com";

describe("CopyableLink", () => {
  it("opens the URL in a new tab and copies it", async () => {
    const user = userEvent.setup();
    render(<CopyableLink url={URL} />);

    const link = screen.getByRole("link", { name: URL });
    expect(link).toHaveAttribute("href", URL);
    expect(link).toHaveAttribute("target", "_blank");

    const copy = screen.getByRole("button", { name: `Copy ${URL}` });
    // Hidden at rest, shown on the pair's hover or keyboard focus.
    expect(copy).toHaveClass("opacity-0", "group-hover:opacity-100");
    await user.click(copy);
    expect(await navigator.clipboard.readText()).toBe(URL);
  });

  it("links somewhere other than the text it shows", () => {
    render(<CopyableLink url="app.acme.com" href={URL} />);

    expect(screen.getByRole("link", { name: "app.acme.com" })).toHaveAttribute("href", URL);
  });

  it("shows a value that opens nothing as text, with its copy", () => {
    const pattern = "https://*-acme.vercel.app";
    render(<CopyableLink url={pattern} href={null} />);

    expect(screen.queryByRole("link")).toBeNull();
    expect(screen.getByText(pattern)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: `Copy ${pattern}` })).toBeInTheDocument();
  });
});
