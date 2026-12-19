import { RouterProvider, createMemoryHistory } from "@tanstack/react-router";
import { render, screen, within } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";

import { appliedConfiguration, NOTHING_APPLIED } from "@/test/configuration.fixture";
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

const API = "http://localhost/api/v1";
const PROJECT_URL = `${API}/projects/proj_test`;
const CONFIGURATION_URL = `${API}/projects/:projectId/configuration`;
const EVENTS_URL = `${API}/projects/:projectId/events`;
const AT = "2026-10-02T14:52:00Z";

function serveProject() {
  server.use(
    http.get(PROJECT_URL, () =>
      HttpResponse.json({
        id: "proj_test",
        name: "Acme",
        origins: [{ pattern: "https://app.acme.com", kind: "primary" }],
        created_at: AT,
        updated_at: AT,
        owning_team_id: "team_1",
      }),
    ),
  );
}

/** `GET /configuration`: what is live now. */
function serveLive(
  configuration: ReturnType<typeof appliedConfiguration> | typeof NOTHING_APPLIED,
) {
  server.use(http.get(CONFIGURATION_URL, () => HttpResponse.json(configuration)));
}

/** `GET /events`, recording what the card asked for. */
function serveEvents(data: unknown[]): URLSearchParams[] {
  const queries: URLSearchParams[] = [];
  server.use(
    http.get(EVENTS_URL, ({ request }) => {
      queries.push(new URL(request.url).searchParams);
      return HttpResponse.json({ events: data });
    }),
  );
  return queries;
}

function live(overrides: Parameters<typeof appliedConfiguration>[0] = {}) {
  return appliedConfiguration({
    applied_at: AT,
    message: "Add phone_number",
    origins: ["https://app.acme.com", "https://www.acme.com"],
    ...overrides,
  });
}

function event(id: string, overrides: Record<string, unknown> = {}) {
  return {
    id,
    project_id: "proj_test",
    team_id: null,
    event_type: "user.deleted",
    category: "entity",
    occurred_at: AT,
    created_at: AT,
    actor_id: "user_admin",
    actor_type: "human",
    entity_type: "user",
    entity_id: "user_gone",
    client_id: "",
    request_id: "req_1",
    session_id: null,
    flow_id: null,
    payload: {},
    metadata: {},
    ...overrides,
  };
}

function renderOverview() {
  const router = createAppRouter({
    history: createMemoryHistory({ initialEntries: [scopedPath("/")] }),
  });
  render(<RouterProvider router={router} />);
  return router;
}

/**
 * Overview is a project's landing and the first row of its sidebar (D35): what
 * the project is, what its primary origins serve, and what happened lately,
 * each handing over to the screen it summarizes.
 */
describe("project overview", () => {
  it("heads the project's sidebar and is where the project lands", async () => {
    serveProject();
    serveLive(live());
    serveEvents([]);
    renderOverview();

    expect(await screen.findByRole("heading", { name: "Acme", level: 1 })).toBeInTheDocument();
    // The site it signs people into, as Projects names it.
    expect(screen.getByText("app.acme.com")).toBeInTheDocument();
    const nav = within(screen.getByRole("navigation", { name: "Primary" }));
    const first = nav.getAllByRole("link")[0];
    expect(first).toHaveTextContent("Overview");
    expect(first).toHaveAttribute("data-active", "true");
  });

  it("shows what the primary origins serve and the commit it came from", async () => {
    serveProject();
    serveLive(
      live({
        version: "dep_01KX3RG8A7F0N9WD3P2E4YM5C2",
        git_sha: "4a5b6c7d8e9f0a1b2c3d4e5f60718293a4b5c6d7",
        git_dirty: true,
      }),
    );
    serveEvents([]);
    renderOverview();

    const card = within(await screen.findByRole("region", { name: "Production" }));
    expect(card.getByText("dep_01KX3RG8A7F0N9WD3P2E4YM5C2")).toBeInTheDocument();
    expect(card.getByText("4a5b6c7")).toBeInTheDocument();
    expect(card.getByText("with uncommitted changes")).toBeInTheDocument();
    expect(card.getByText("Add phone_number")).toBeInTheDocument();
    expect(card.getByRole("link", { name: "https://app.acme.com" })).toHaveAttribute(
      "href",
      "https://app.acme.com",
    );
    expect(card.getByRole("link", { name: "https://www.acme.com" })).toBeInTheDocument();
    // Its history is in git: there is no deployments page to hand over to.
    expect(card.queryByRole("link", { name: "Deployments" })).toBeNull();
  });

  it("leaves out the commit when the apply named none", async () => {
    serveProject();
    serveLive(live());
    serveEvents([]);
    renderOverview();

    const card = within(await screen.findByRole("region", { name: "Production" }));
    expect(await card.findByText("Add phone_number")).toBeInTheDocument();
    expect(card.queryByText("Commit")).toBeNull();
  });

  it("lists the newest audit events, each opening, and hands over to Events", async () => {
    serveProject();
    serveLive(NOTHING_APPLIED);
    const queries = serveEvents([
      event("evt_2", { event_type: "user.created", entity_id: "user_new" }),
      event("evt_1"),
    ]);
    renderOverview();

    const card = within(await screen.findByRole("region", { name: "Recent activity" }));
    expect(card.getAllByRole("listitem")).toHaveLength(2);
    expect(card.getByRole("link", { name: "user.created" })).toHaveAttribute(
      "href",
      // Opened over the audit view, which the card heads.
      scopedPath("/events/evt_2?view=audit"),
    );
    expect(card.getByText("user_new")).toBeInTheDocument();
    // Events' default view, the audit events, and only a handful of them.
    expect(queries).toHaveLength(1);
    expect(queries[0]?.get("limit")).toBe("5");
    expect(queries[0]?.getAll("category")).not.toContain("request");
    expect(card.getByRole("link", { name: "Events" }).getAttribute("href")).toMatch(/^\/events\?/);
  });

  it("says when nothing is live and nothing has happened", async () => {
    serveProject();
    serveLive(NOTHING_APPLIED);
    serveEvents([]);
    renderOverview();

    const production = within(await screen.findByRole("region", { name: "Production" }));
    expect(
      production.getByText(/Nothing is live on this project.s primary origins yet\./),
    ).toBeInTheDocument();
    const activity = within(screen.getByRole("region", { name: "Recent activity" }));
    expect(activity.getByText("This project has no audit events.")).toBeInTheDocument();
  });

  it("keeps the page when one card's read is refused", async () => {
    serveProject();
    server.use(
      http.get(CONFIGURATION_URL, () =>
        HttpResponse.json(
          {
            code: "user.permission_denied",
            message: "You may not read this project's configuration.",
          },
          { status: 403 },
        ),
      ),
    );
    serveEvents([event("evt_1")]);
    renderOverview();

    const production = within(await screen.findByRole("region", { name: "Production" }));
    expect(
      production.getByText("You may not read this project's configuration."),
    ).toBeInTheDocument();
    const activity = within(screen.getByRole("region", { name: "Recent activity" }));
    expect(activity.getByRole("link", { name: "user.deleted" })).toBeInTheDocument();
  });
});
