import { RouterProvider, createMemoryHistory } from "@tanstack/react-router";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { scopedPath } from "@/test/project-scope.fixture";
import { server } from "@/test/msw";
import { createAppRouter } from "@/router";

// The `_authed` layout guards every screen behind `GET /sessions/me`
// (Console ADR 0003); mock the auth module so routes render as signed in.
vi.mock("@/auth/session", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/auth/session")>();
  const { makeTestSession } = await import("@/test/session.fixture");
  return { ...actual, fetchSession: vi.fn(async () => makeTestSession()) };
});

const PROJECT_ID = "proj_1";
const PROJECT_URL = `http://localhost/api/v1/projects/${PROJECT_ID}`;
// The project's Settings also read its members and role assignments on their Members page
// (#1238, #2857), its variables and its password policy; empty answers keep these tests
// about the project itself. The person can act on the project, so the context
// switcher names it from their list rather than by its id while its own read is
// in flight.
beforeEach(() =>
  server.use(
    http.get(`${PROJECT_URL}/members`, () => HttpResponse.json({ members: [] })),
    http.post(`http://localhost/api/v1/projects/:projectId/role_assignments/query`, () =>
      HttpResponse.json({ role_assignments: [] }),
    ),
    http.get(`http://localhost/api/v1/projects/:projectId/variables`, () => HttpResponse.json({})),
    http.get(`http://localhost/api/v1/projects/:projectId/deployments`, () =>
      HttpResponse.json({ deployments: [], next_page_token: null }),
    ),
    http.get("http://localhost/api/v1/platform/users/me/projects", () =>
      HttpResponse.json({ projects: [{ id: PROJECT_ID, name: "River" }] }),
    ),
  ),
);

function project(overrides: Record<string, unknown> = {}) {
  return {
    id: PROJECT_ID,
    name: "River",
    origins: [],
    created_at: "2026-07-08T09:00:00Z",
    updated_at: "2026-07-08T09:00:00Z",
    ...overrides,
  };
}

async function renderDetail(path = scopedPath("/project", PROJECT_ID)) {
  const router = createAppRouter({
    history: createMemoryHistory({ initialEntries: [path] }),
  });
  render(<RouterProvider router={router} />);
  return router;
}

describe("project detail", () => {
  it("opens the page a project link names, with that project selected", async () => {
    // `/projects/{id}` is kept for links that name a project; the page lives at
    // the scoped `/project`, so the sidebar and switcher follow the one named.
    // Its Settings open on their first page, General (D40).
    server.use(http.get(PROJECT_URL, () => HttpResponse.json(project())));
    const router = await renderDetail(`/projects/${PROJECT_ID}`);

    expect(await screen.findByRole("heading", { name: "River" })).toBeInTheDocument();
    await waitFor(() => expect(router.state.resolvedLocation?.pathname).toBe("/project/general"));
    expect(router.state.resolvedLocation?.search).toMatchObject({ project: PROJECT_ID });
  });

  it("renders the name, the id and the created date", async () => {
    server.use(http.get(PROJECT_URL, () => HttpResponse.json(project())));
    await renderDetail();

    expect(await screen.findByRole("heading", { name: "River" })).toBeInTheDocument();
    expect(screen.getByText(PROJECT_ID)).toBeInTheDocument();
    expect(screen.getByText("Project ID")).toBeInTheDocument();
    expect(screen.getByText("Created")).toBeInTheDocument();
  });

  it("titles the card that holds the name for the project", async () => {
    server.use(http.get(PROJECT_URL, () => HttpResponse.json(project())));
    await renderDetail();

    expect(await screen.findByRole("heading", { name: "Project details" })).toBeInTheDocument();
  });

  it("leaves out the issuer the API does not carry", async () => {
    server.use(http.get(PROJECT_URL, () => HttpResponse.json(project())));
    await renderDetail();
    await screen.findByRole("heading", { name: "River" });

    // The design draws an `ISSUER` cell, but no issuer field exists on the
    // project. An empty labelled cell would read as "this project has no
    // issuer" rather than "the API cannot say".
    expect(screen.queryByText(/issuer/i)).not.toBeInTheDocument();
  });

  it("keeps Save disabled until the name changes", async () => {
    server.use(http.get(PROJECT_URL, () => HttpResponse.json(project())));
    await renderDetail();

    const field = await screen.findByLabelText("Project name");
    const save = screen.getByRole("button", { name: "Save" });
    expect(save).toBeDisabled();

    await userEvent.type(field, " Delta");
    expect(save).toBeEnabled();
  });

  it("saves the new name through PATCH", async () => {
    const patched: unknown[] = [];
    server.use(
      http.get(PROJECT_URL, () => HttpResponse.json(project())),
      http.patch(PROJECT_URL, async ({ request }) => {
        patched.push(await request.json());
        return HttpResponse.json(project({ name: "Delta" }));
      }),
    );
    await renderDetail();

    const field = await screen.findByLabelText("Project name");
    await userEvent.clear(field);
    await userEvent.type(field, "Delta");
    await userEvent.click(screen.getByRole("button", { name: "Save" }));

    // `name` is the property `PATCH /projects/{project_id}` accepts.
    expect(patched).toEqual([{ name: "Delta" }]);
  });

  it("surfaces the server's message when the save is refused", async () => {
    server.use(
      http.get(PROJECT_URL, () => HttpResponse.json(project())),
      // ADR 030: the payload's `message` is the human-facing string.
      http.patch(PROJECT_URL, () =>
        HttpResponse.json({ message: "That name is already taken." }, { status: 409 }),
      ),
    );
    await renderDetail();

    const field = await screen.findByLabelText("Project name");
    await userEvent.clear(field);
    await userEvent.type(field, "Taken");
    await userEvent.click(screen.getByRole("button", { name: "Save" }));

    expect(await screen.findByText("That name is already taken.")).toBeInTheDocument();
  });
});

describe("project detail on a deployment with cells", () => {
  const CELL_PROJECT_ID = "proj_us1_01JZCELLPROJECT0000000000";
  const CELL_PROJECT_URL = `http://localhost/api/v1/projects/${CELL_PROJECT_ID}`;

  /** Serves the project in us1, and the deployment's cells. */
  function inACell(residencies: unknown[]) {
    server.use(
      http.get(CELL_PROJECT_URL, () => HttpResponse.json(project({ id: CELL_PROJECT_ID }))),
      http.get(`${CELL_PROJECT_URL}/members`, () => HttpResponse.json({ members: [] })),
      http.get("http://localhost/api/v1/platform/users/me/projects", () =>
        HttpResponse.json({ projects: [{ id: CELL_PROJECT_ID, name: "River" }] }),
      ),
      http.get("http://localhost/api/v1/platform/residencies", () =>
        HttpResponse.json({ residencies }),
      ),
    );
  }

  it("names the project's region in its header", async () => {
    inACell([
      { id: "eu1", jurisdiction: "eu", platform: true },
      { id: "us1", jurisdiction: "us", platform: false },
    ]);
    await renderDetail(scopedPath("/project", CELL_PROJECT_ID));

    expect(await screen.findByText("us1 (US)")).toBeInTheDocument();
    expect(screen.getByText("Region")).toBeInTheDocument();
  });

  it("says what is kept in the project's region and what in the platform's", async () => {
    inACell([
      { id: "eu1", jurisdiction: "eu", platform: true },
      { id: "us1", jurisdiction: "us", platform: false },
    ]);
    await renderDetail(scopedPath("/project", CELL_PROJECT_ID));

    expect(await screen.findByText("Where data is kept")).toBeInTheDocument();
    expect(screen.getByText("Project region, us1 (US)")).toBeInTheDocument();
    expect(screen.getByText("Platform region, eu1 (EU)")).toBeInTheDocument();
  });

  it("says it in one row when the project is in the platform's region", async () => {
    inACell([{ id: "us1", jurisdiction: "us", platform: true }]);
    await renderDetail(scopedPath("/project", CELL_PROJECT_ID));

    expect(await screen.findByText("Region, us1 (US)")).toBeInTheDocument();
    expect(screen.queryByText(/^(Project|Platform) region/)).not.toBeInTheDocument();
  });

  it("names no region without cells", async () => {
    inACell([]);
    await renderDetail(scopedPath("/project", CELL_PROJECT_ID));
    await screen.findByRole("heading", { name: "River" });

    expect(screen.queryByText("Region")).not.toBeInTheDocument();
    expect(screen.queryByText("Where data is kept")).not.toBeInTheDocument();
  });
});
