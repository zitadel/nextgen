import { RouterProvider, createMemoryHistory } from "@tanstack/react-router";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";
import { scopedPath } from "@/test/project-scope.fixture";
import { server } from "@/test/msw";
import { expectPinnedMenu } from "@/test/pinned-menu";
import { createAppRouter } from "../../../router";

// The `_authed` layout guards every screen behind `GET /sessions/me`
// (Console ADR 0003); mock the auth module so routes render as signed in.
vi.mock("@/auth/session", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/auth/session")>();
  const { makeTestSession } = await import("@/test/session.fixture");
  return { ...actual, fetchSession: vi.fn(async () => makeTestSession()) };
});

const TEAMS_URL = `http://localhost/api/v1/projects/:projectId/teams/query`;

/** The same locale-derived string the screen renders, rather than one locale's output. */
function expectedDate(value: string): string {
  return new Date(value).toLocaleDateString(undefined, {
    day: "numeric",
    month: "short",
    year: "numeric",
  });
}

function team(overrides: Record<string, unknown> = {}) {
  return {
    id: "team_1",
    name: "Acme Web",
    status: "active",
    created_at: "2026-07-08T09:00:00Z",
    updated_at: "2026-07-08T09:00:00Z",
    ...overrides,
  };
}

async function renderTeams(entry = "/teams") {
  const router = createAppRouter({
    history: createMemoryHistory({ initialEntries: [scopedPath(entry)] }),
  });
  render(<RouterProvider router={router} />);
  return router;
}

/** Records every `POST /teams/query` body, so the filter sent can be asserted. */
function recordQueries(response: () => Response) {
  const bodies: Record<string, unknown>[] = [];
  server.use(
    http.post(TEAMS_URL, async ({ request }) => {
      bodies.push((await request.json()) as Record<string, unknown>);
      return response();
    }),
  );
  return bodies;
}

const ACTIVE_FILTER = { field: "status", operation: "equals", value: "active" };

describe("teams screen", () => {
  it("renders the heading, a team row and its status", async () => {
    server.use(http.post(TEAMS_URL, () => HttpResponse.json({ teams: [team()] })));
    await renderTeams();

    expect(await screen.findByRole("heading", { name: "Teams" })).toBeInTheDocument();
    const table = within(await screen.findByRole("table"));
    // Scoped to the table: the app shell's context switcher also renders a team
    // name.
    expect(table.getByRole("link", { name: "Acme Web" })).toBeInTheDocument();
    expect(table.getByText("Active")).toBeInTheDocument();
    expect(table.getByText(expectedDate("2026-07-08T09:00:00Z"))).toBeInTheDocument();
    expectPinnedMenu(
      table.getByRole("columnheader", { name: "Actions" }),
      table.getByRole("button", { name: "Actions for Acme Web" }),
    );
  });

  it("calls a deactivated team inactive", async () => {
    server.use(
      http.post(TEAMS_URL, () =>
        HttpResponse.json({
          teams: [team({ id: "team_2", name: "Acme Mobile", status: "deactivated" })],
        }),
      ),
    );
    await renderTeams();

    const table = within(await screen.findByRole("table"));
    expect(table.getByText("Inactive")).toBeInTheDocument();
    expect(table.queryByText("Deactivated")).not.toBeInTheDocument();
  });

  it("explains how to create the first team, beside the button that adds one", async () => {
    server.use(http.post(TEAMS_URL, () => HttpResponse.json({ teams: [] })));
    await renderTeams();

    expect(await screen.findByRole("heading", { name: "No teams yet" })).toBeInTheDocument();
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
    expect(screen.getByRole("code")).toHaveTextContent(
      'npx @zitadel/cli@latest team create --name "My team"',
    );
    const docs = screen.getByRole("link", { name: "Read documentation" });
    expect(docs).toHaveAttribute("href", "https://preview.zitadel.com/docs/reference/api/teams");
    expect(docs).toHaveAttribute("target", "_blank");
    expect(screen.getByRole("button", { name: "Add team" })).toBeEnabled();
  });

  it("keeps the table, with one line, when no team is inactive", async () => {
    server.use(http.post(TEAMS_URL, () => HttpResponse.json({ teams: [] })));
    await renderTeams("/teams?status=deactivated");

    const table = within(await screen.findByRole("table"));
    expect(table.getByText("No inactive teams.")).toBeInTheDocument();
    expect(screen.queryByText("No teams yet")).not.toBeInTheDocument();
  });

  it("opens the team when the row is clicked", async () => {
    server.use(
      http.post(TEAMS_URL, () => HttpResponse.json({ teams: [team()] })),
      // The click opens the team's page, whose loader reads the team and its members.
      http.get(`http://localhost/api/v1/projects/:projectId/teams/${team().id}`, () =>
        HttpResponse.json(team()),
      ),
      http.post("*/api/v1/projects/:project_id/users/query", () =>
        HttpResponse.json({ users: [] }),
      ),
    );
    const router = await renderTeams();

    const row = (await screen.findByRole("link", { name: "Acme Web" })).closest("tr");
    expect(row).not.toBeNull();
    await userEvent.click(row as HTMLElement);

    // The team's page, not only its URL: the test ends once the page has read
    // its team, rather than with that read still in flight.
    expect(await screen.findByRole("heading", { name: "Acme Web" })).toBeInTheDocument();
    await waitFor(() =>
      expect(router.state.resolvedLocation?.pathname).toBe(`/teams/${team().id}/users`),
    );
  });

  it("offers View team from the row menu", async () => {
    server.use(http.post(TEAMS_URL, () => HttpResponse.json({ teams: [team()] })));
    await renderTeams();

    await userEvent.click(await screen.findByRole("button", { name: "Actions for Acme Web" }));
    const item = await screen.findByRole("menuitem", { name: "View team" });
    expect(item).toHaveAttribute("href", scopedPath(`/teams/${team().id}`));
  });

  it("creates a team from the Add drawer", async () => {
    const created: unknown[] = [];
    server.use(
      http.post(TEAMS_URL, () => HttpResponse.json({ teams: [] })),
      http.post(`http://localhost/api/v1/projects/:projectId/teams`, async ({ request }) => {
        created.push(await request.json());
        return HttpResponse.json(team());
      }),
    );
    await renderTeams();

    await userEvent.click(await screen.findByRole("button", { name: "Add team" }));

    const name = await screen.findByLabelText("Team name");
    // `POST /teams` takes a single `name`, so the drawer is one field — not
    // schema-driven the way the Add user drawer is.
    expect(screen.getByRole("button", { name: "Add team" })).toBeDisabled();
    await userEvent.type(name, "Acme Web");
    await userEvent.click(screen.getByRole("button", { name: "Add team" }));

    // The drawer closes once the team is created and the list has been read again.
    await waitFor(() => expect(screen.queryByLabelText("Team name")).not.toBeInTheDocument());
    expect(created).toEqual([{ name: "Acme Web" }]);
    // Names the team, as the toasts for a removed member or a cancelled invitation do.
    expect(await screen.findByText("Acme Web added")).toBeInTheDocument();
  });

  it("appends the next page and drops the button when the list is complete", async () => {
    let call = 0;
    const bodies = recordQueries(() => {
      call += 1;
      return call === 1
        ? HttpResponse.json({ teams: [team()], next_page_token: "page-2" })
        : HttpResponse.json({ teams: [team({ id: "team_2", name: "Acme Mobile" })] });
    });
    await renderTeams();

    const loadMore = await screen.findByRole("button", { name: "Load more" });
    await userEvent.click(loadMore);

    expect(await screen.findByRole("link", { name: "Acme Mobile" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Acme Web" })).toBeInTheDocument();
    // Absent rather than disabled: its absence is how the screen says the list
    // is complete (design decisions log D5 — no total count to show instead).
    expect(screen.queryByRole("button", { name: "Load more" })).not.toBeInTheDocument();
    // The token answers the question the first page asked, so page 2 repeats it.
    expect(bodies[1]).toMatchObject({ page_token: "page-2", filter: [ACTIVE_FILTER] });
  });

  it("asks for active teams, and for deactivated ones under the Inactive tab", async () => {
    const bodies = recordQueries(() => HttpResponse.json({ teams: [team()] }));
    await renderTeams();

    await screen.findByRole("table");
    // The tabs are a server-side filter, not a client-side narrowing of the
    // fetched page — `status` is a `team-filter-field`.
    expect(bodies.at(-1)).toMatchObject({ filter: [ACTIVE_FILTER] });

    await userEvent.click(screen.getByRole("tab", { name: "Inactive" }));

    await waitFor(() =>
      expect(bodies.at(-1)).toMatchObject({
        filter: [{ field: "status", operation: "equals", value: "deactivated" }],
      }),
    );
  });

  it("starts from the tab the URL carries", async () => {
    const bodies = recordQueries(() => HttpResponse.json({ teams: [team()] }));
    await renderTeams("/teams?status=deactivated");

    await screen.findByRole("table");
    expect(bodies.at(-1)).toMatchObject({
      filter: [{ field: "status", operation: "equals", value: "deactivated" }],
    });
    expect(screen.getByRole("tab", { name: "Inactive" })).toHaveAttribute("aria-selected", "true");
  });
});
