import { RouterProvider, createMemoryHistory } from "@tanstack/react-router";
import { render, screen } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";

import { scopedPath } from "@/test/project-scope.fixture";
import { server } from "@/test/msw";
import { createAppRouter } from "../../../router";

// The `_authed` layout guards every screen behind `GET /sessions/me`
// (Console ADR 0003); mock the auth module so routes render as signed in.
vi.mock("@/auth/session", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/auth/session")>();
  const { makeTestSession } = await import("@/test/session.fixture");
  return { ...actual, fetchSession: vi.fn(async () => makeTestSession()) };
});

function renderAccount() {
  const router = createAppRouter({
    history: createMemoryHistory({ initialEntries: [scopedPath("/account")] }),
  });
  render(<RouterProvider router={router} />);
}

describe("account", () => {
  it("shows who is signed in, read-only, and what they allowed", async () => {
    server.use(
      http.get("*/api/v1/users/me", () =>
        HttpResponse.json({
          id: "user_1",
          identifier: "maya@example.com",
          identifier_property: "email",
          attributes: { email: "maya@example.com" },
        }),
      ),
    );
    renderAccount();

    expect(await screen.findByRole("heading", { name: "Account", level: 1 })).toBeVisible();
    expect(screen.getByText("maya@example.com")).toBeVisible();
    // Nothing edits the profile here: the agent does, over MCP.
    expect(screen.queryByRole("textbox")).toBeNull();
    expect(screen.queryByRole("button", { name: /save/i })).toBeNull();
    expect(screen.getByText("Not set")).toBeVisible();
    expect(screen.getByText("Connected apps")).toBeVisible();
  });
});
