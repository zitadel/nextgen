import { render, screen } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";

import { server } from "@/test/msw";

import { SetupCommand } from "./setup-command";

vi.mock("@/addon/analytics", () => ({ trackEvent: vi.fn() }));

describe("SetupCommand", () => {
  it("asks for no region on a server without regions", async () => {
    render(<SetupCommand />);
    expect(await screen.findByText(/setup/)).toBeInTheDocument();
    expect(screen.queryByLabelText("Data region")).not.toBeInTheDocument();
    expect(screen.getByText(/setup/).textContent).not.toContain("--region");
  });

  it("offers the regions, the primary one chosen, and names no region for it", async () => {
    server.use(
      http.get("*/api/v1/regions", () =>
        HttpResponse.json({
          regions: [
            { name: "aws-eu-central-1", primary: true },
            { name: "aws-us-east-1", primary: false },
          ],
        }),
      ),
    );
    render(<SetupCommand />);
    expect(await screen.findByLabelText("Data region")).toBeInTheDocument();
    expect(screen.getByText(/aws-eu-central-1/)).toBeInTheDocument();
    expect(screen.getByText(/setup/).textContent).not.toContain("--region");
  });
});
