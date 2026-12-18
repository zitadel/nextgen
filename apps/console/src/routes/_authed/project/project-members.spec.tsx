import { RouterProvider, createMemoryHistory } from "@tanstack/react-router";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";
import { formatDate } from "@/lib/date";
import { scopedPath } from "@/test/project-scope.fixture";
import { makeTestSession } from "@/test/session.fixture";
import { server } from "@/test/msw";
import { createAppRouter } from "../../../router";
import { projectOf } from "@/test/project-of";
import { NOTHING_APPLIED } from "@/test/configuration.fixture";

// The `_authed` layout guards every screen behind `GET /sessions/me`
// (Console ADR 0003); mock the auth module so routes render as signed in.
vi.mock("@/auth/session", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/auth/session")>();
  const { makeTestSession } = await import("@/test/session.fixture");
  return { ...actual, fetchSession: vi.fn(async () => makeTestSession()) };
});

/**
 * The project's Members page (#2857). The rows come from the members list and
 * the role assignments of the route's project, never the console's own (platform)
 * project; the grouping rules themselves are `members.spec.ts`'s. This spec
 * covers what the page does with them: the cells, a team's disclosure, and
 * the row menus and their confirmations.
 */
const PROJECT_ID = "proj_1";
const PROJECTS_URL = "http://localhost/api/v1/projects";
const ROLE_ASSIGNMENTS_URL = `http://localhost/api/v1/projects/:projectId/role_assignments`;
const ROLE_ASSIGNMENTS_QUERY_URL = `${ROLE_ASSIGNMENTS_URL}/query`;
/** The signed-in address, read from the fixture rather than restated here. */
const SELF = makeTestSession().user?.identifier ?? "";

async function renderProject(projectId = PROJECT_ID) {
  const router = createAppRouter({
    history: createMemoryHistory({ initialEntries: [scopedPath("/project", projectId)] }),
  });
  render(<RouterProvider router={router} />);
  return router;
}

function project(id = PROJECT_ID, name = "Acme") {
  return {
    id,
    name,
    origins: [],
    created_at: "2026-07-08T09:00:00Z",
    updated_at: "2026-07-08T09:00:00Z",
  };
}

const OPS = { team_id: "team_ops", name: "Ops" };
const MAYA = { user_id: "user_maya", display: "Maya Patel", identifier: "maya@acme.com" };
const ADA = { user_id: "user_ada", display: "Ada Lovelace", identifier: "ada@acme.com" };

function roleAssignment(overrides: Record<string, unknown> = {}) {
  return {
    id: "asgn_1",
    project_id: PROJECT_ID,
    object_type: "project",
    role: "admin",
    created_at: "2026-09-01T10:00:00Z",
    user: MAYA,
    ...overrides,
  };
}

/** One person on the members list, with the sources they hold. */
function member(user: Record<string, unknown>, role: string, sources: Record<string, unknown>[]) {
  return { user, role, sources };
}

/**
 * The project, its members and its role assignments. Records the project each members
 * read and each `POST /role_assignments/query` was scoped to.
 */
function stubProject(
  {
    members = [],
    roleAssignments = [],
  }: { members?: Record<string, unknown>[]; roleAssignments?: Record<string, unknown>[] } = {},
  record = project(),
) {
  const memberReads: string[] = [];
  const roleAssignmentReads: (string | null)[] = [];
  const limits: (string | null)[] = [];
  server.use(
    http.get(`${PROJECTS_URL}/:id`, () => HttpResponse.json(record)),
    http.get(`http://localhost/api/v1/projects/:projectId/variables`, () => HttpResponse.json({})),
    http.get(`http://localhost/api/v1/projects/:projectId/configuration`, () =>
      HttpResponse.json(NOTHING_APPLIED),
    ),
    http.get(`${PROJECTS_URL}/:id/members`, ({ params, request }) => {
      memberReads.push(params.id as string);
      limits.push(new URL(request.url).searchParams.get("limit"));
      return HttpResponse.json({ members });
    }),
    http.post(ROLE_ASSIGNMENTS_QUERY_URL, async ({ request }) => {
      roleAssignmentReads.push(projectOf(request.url));
      const body = (await request.json()) as { limit?: number };
      limits.push(String(body.limit));
      return HttpResponse.json({ role_assignments: roleAssignments });
    }),
    // The Invitations tab is read with the page; its own spec covers it.
    http.get(`http://localhost/api/v1/projects/:projectId/invitations`, () =>
      HttpResponse.json({ invitations: [], next_page_token: null }),
    ),
  );
  return { memberReads, roleAssignmentReads, limits };
}

/** Every `DELETE /role_assignments/{role_assignment_id}` the console sends, with the project it named. */
function stubDeleteRoleAssignment() {
  const deleted: { id: string; projectId: string | null }[] = [];
  server.use(
    http.delete(`${ROLE_ASSIGNMENTS_URL}/:id`, ({ params, request }) => {
      deleted.push({
        id: params.id as string,
        projectId: projectOf(request.url),
      });
      return new HttpResponse(null, { status: 204 });
    }),
  );
  return deleted;
}

function membersTable() {
  return within(screen.getByRole("region", { name: "Members" }));
}

/** Opens Members from the project's Settings list, where the table lives. */
async function openMembers() {
  const nav = within(await screen.findByRole("navigation", { name: "Project settings" }));
  await userEvent.click(nav.getByRole("link", { name: "Members" }));
  return within(await screen.findByRole("region", { name: "Members" }));
}

/** The row labelled by a person or team, found by its name. */
function row(name: string) {
  return within(membersTable().getByRole("row", { name: new RegExp(name) }));
}

/** From any page: opens Members, then the row's menu, then its confirmation. */
async function openRemove(name: string, item = "Remove access") {
  await openMembers();
  await userEvent.click(screen.getByRole("button", { name: `Actions for ${name}` }));
  await userEvent.click(await screen.findByRole("menuitem", { name: item }));
  return within(await screen.findByRole("alertdialog"));
}

describe("project members", () => {
  it("reads the members and the role assignments of the route's project", async () => {
    const { memberReads, roleAssignmentReads, limits } = stubProject({
      members: [member(MAYA, "admin", [{ type: "role_assignment", role_assignment_id: "asgn_1" }])],
      roleAssignments: [roleAssignment()],
    });
    await renderProject();

    const section = await openMembers();
    expect(memberReads).toEqual([PROJECT_ID]);
    expect(roleAssignmentReads).toEqual([PROJECT_ID]);
    // Both are read to the end, so at the server's largest page.
    expect(limits).toEqual(["100", "100"]);
    const maya = row("Maya Patel");
    // The identifier under the display name, the role, and no end date.
    expect(maya.getByText("maya@acme.com")).toBeInTheDocument();
    expect(maya.getByText("Admin")).toBeInTheDocument();
    expect(maya.getByText("—")).toBeInTheDocument();
    expect(section.getAllByRole("columnheader").map((cell) => cell.textContent)).toEqual([
      "Member",
      "Role",
      "Expires at",
      "Actions",
    ]);
  });

  it("marks the viewer's own row, and says why it has no action", async () => {
    // Leaving a project has no endpoint yet (#2863).
    stubProject({
      roleAssignments: [roleAssignment({ user: { user_id: "user_test", identifier: SELF } })],
    });
    await renderProject();

    await openMembers();
    const self = row(SELF);
    expect(self.getByText("You")).toBeInTheDocument();
    expect(self.queryByRole("button", { name: /Actions for/ })).not.toBeInTheDocument();
  });

  it("badges the owning team as owner, with no action", async () => {
    const owners = { team_id: "team_owners", name: "Owners" };
    stubProject({ members: [member(ADA, "admin", [{ type: "owning_team", team: owners }])] });
    await renderProject();

    await openMembers();
    const team = row("Owners");
    expect(team.getByText("Owner")).toBeInTheDocument();
    expect(team.getByText("Team")).toBeInTheDocument();
    expect(team.queryByRole("button", { name: /Actions for/ })).not.toBeInTheDocument();
  });

  it("shows when a role assignment ends, and when it has", async () => {
    stubProject({
      roleAssignments: [
        roleAssignment({ expires_at: "2099-12-31T00:00:00Z" }),
        roleAssignment({ id: "asgn_2", user: ADA, expires_at: "2020-01-01T00:00:00Z" }),
      ],
    });
    await renderProject();

    await openMembers();
    expect(row("Maya Patel").getByText(formatDate("2099-12-31T00:00:00Z"))).toBeInTheDocument();
    expect(row("Ada Lovelace").getByText("Expired")).toBeInTheDocument();
  });

  it("opens a team to the people who hold the project through it", async () => {
    stubProject({
      members: [
        member(ADA, "editor", [
          { type: "role_assignment", role_assignment_id: "asgn_ops", team: OPS },
        ]),
      ],
      roleAssignments: [
        roleAssignment({ id: "asgn_ops", role: "editor", user: undefined, team: OPS }),
      ],
    });
    await renderProject();

    await openMembers();
    const ops = row("Ops");
    expect(ops.getByText("Team")).toBeInTheDocument();
    expect(ops.getByText("1 member")).toBeInTheDocument();
    expect(membersTable().queryByText("Ada Lovelace")).not.toBeInTheDocument();

    await userEvent.click(ops.getByRole("button", { name: "Show the members of Ops" }));
    expect(row("Ada Lovelace").getByText("Via team")).toBeInTheDocument();
    expect(ops.getByRole("button", { name: "Hide the members of Ops" })).toHaveAttribute(
      "aria-expanded",
      "true",
    );
  });

  it("marks the viewer among a team's people", async () => {
    const self = { user_id: "user_test", identifier: SELF };
    stubProject({
      members: [
        member(self, "editor", [
          { type: "role_assignment", role_assignment_id: "asgn_ops", team: OPS },
        ]),
      ],
      roleAssignments: [
        roleAssignment({ id: "asgn_ops", role: "editor", user: undefined, team: OPS }),
      ],
    });
    await renderProject();

    await openMembers();
    await userEvent.click(row("Ops").getByRole("button", { name: "Show the members of Ops" }));
    expect(membersTable().getByText(`${SELF} (you)`)).toBeInTheDocument();
  });

  it("leaves a team nobody is listed in closed, with nothing to toggle", async () => {
    stubProject({
      roleAssignments: [
        roleAssignment({ id: "asgn_ops", role: "editor", user: undefined, team: OPS }),
      ],
    });
    await renderProject();

    await openMembers();
    const ops = row("Ops");
    expect(ops.getByText("No members")).toBeInTheDocument();
    expect(ops.queryByRole("button", { name: /members of Ops/ })).not.toBeInTheDocument();
    const rows = membersTable().getAllByRole("row").length;
    await userEvent.click(ops.getByText("Editor"));
    expect(membersTable().getAllByRole("row")).toHaveLength(rows);
  });

  it("opens and closes a team on a click anywhere in its row, but not from its menu", async () => {
    stubProject({
      members: [
        member(ADA, "editor", [
          { type: "role_assignment", role_assignment_id: "asgn_ops", team: OPS },
        ]),
      ],
      roleAssignments: [
        roleAssignment({ id: "asgn_ops", role: "editor", user: undefined, team: OPS }),
      ],
    });
    await renderProject();

    await openMembers();
    await userEvent.click(row("Ops").getByText("Editor"));
    expect(row("Ada Lovelace").getByText("Via team")).toBeInTheDocument();

    // The menu and its confirmation, portalled out of the row, leave it as it is.
    await userEvent.click(screen.getByRole("button", { name: "Actions for Ops" }));
    await userEvent.click(await screen.findByRole("menuitem", { name: "Remove access" }));
    const dialog = within(await screen.findByRole("alertdialog"));
    await userEvent.click(dialog.getByText("Remove access?"));
    await userEvent.click(dialog.getByRole("button", { name: "Cancel" }));
    expect(row("Ada Lovelace").getByText("Via team")).toBeInTheDocument();

    await userEvent.click(row("Ops").getByText("Editor"));
    expect(membersTable().queryByText("Ada Lovelace")).not.toBeInTheDocument();
  });

  it("removes a person's access from the route's project after confirming", async () => {
    stubProject({ roleAssignments: [roleAssignment()] });
    const deleted = stubDeleteRoleAssignment();
    await renderProject();

    const dialog = await openRemove("Maya Patel");
    expect(dialog.getByText("Remove access?")).toBeInTheDocument();
    expect(
      dialog.getByText(
        "Maya Patel will lose access to this project, unless they hold it through a team.",
      ),
    ).toBeInTheDocument();
    await userEvent.click(dialog.getByRole("button", { name: "Remove access" }));
    expect(await screen.findByText("Access removed")).toBeInTheDocument();

    await waitFor(() => expect(deleted).toEqual([{ id: "asgn_1", projectId: PROJECT_ID }]));
  });

  it("says access has already expired when clearing an expired row", async () => {
    stubProject({ roleAssignments: [roleAssignment({ expires_at: "2026-01-01T00:00:00Z" })] });
    await renderProject();

    const dialog = await openRemove("Maya Patel");
    expect(
      dialog.getByText(
        "Maya Patel's access to this project has expired. This removes it from the list.",
      ),
    ).toBeInTheDocument();
  });

  it("says a person keeps the project through their team", async () => {
    stubProject({
      members: [
        member(MAYA, "admin", [
          { type: "role_assignment", role_assignment_id: "asgn_ops", team: OPS },
        ]),
      ],
      roleAssignments: [
        roleAssignment(),
        roleAssignment({ id: "asgn_ops", user: undefined, team: OPS }),
      ],
    });
    await renderProject();

    const dialog = await openRemove("Maya Patel");
    expect(
      dialog.getByText("Maya Patel keeps access to this project through Ops."),
    ).toBeInTheDocument();
  });

  it("removes a team's access, naming how many people it takes it from", async () => {
    stubProject({
      members: [
        member(ADA, "editor", [
          { type: "role_assignment", role_assignment_id: "asgn_ops", team: OPS },
        ]),
        member(MAYA, "editor", [
          { type: "role_assignment", role_assignment_id: "asgn_ops", team: OPS },
        ]),
      ],
      roleAssignments: [
        roleAssignment({ id: "asgn_ops", role: "editor", user: undefined, team: OPS }),
      ],
    });
    const deleted = stubDeleteRoleAssignment();
    await renderProject();

    const dialog = await openRemove("Ops");
    expect(
      dialog.getByText(
        "Ops will lose access to this project, and so will its 2 members unless they hold it another way.",
      ),
    ).toBeInTheDocument();
    await userEvent.click(dialog.getByRole("button", { name: "Remove access" }));
    await waitFor(() => expect(deleted).toEqual([{ id: "asgn_ops", projectId: PROJECT_ID }]));
  });

  it("removes the weaker of two roles, keeping the stronger", async () => {
    stubProject({
      roleAssignments: [roleAssignment(), roleAssignment({ id: "asgn_2", role: "editor" })],
    });
    const deleted = stubDeleteRoleAssignment();
    await renderProject();

    await openMembers();
    expect(row("Maya Patel").getByText("Admin, Editor")).toBeInTheDocument();
    const dialog = await openRemove("Maya Patel", "Remove role");
    expect(dialog.getByText("Remove editor role?")).toBeInTheDocument();
    expect(dialog.getByText("Maya Patel keeps admin access to this project.")).toBeInTheDocument();

    await userEvent.click(dialog.getByRole("button", { name: "Remove role" }));
    expect(await screen.findByText("Role removed")).toBeInTheDocument();
    await waitFor(() => expect(deleted).toEqual([{ id: "asgn_2", projectId: PROJECT_ID }]));
  });

  it("says when the kept role ends", async () => {
    stubProject({
      roleAssignments: [
        roleAssignment({ expires_at: "2099-03-01T00:00:00Z" }),
        roleAssignment({ id: "asgn_2", role: "viewer" }),
      ],
    });
    await renderProject();

    const dialog = await openRemove("Maya Patel", "Remove role");
    expect(
      dialog.getByText(
        `Maya Patel keeps admin access to this project until ${formatDate("2099-03-01T00:00:00Z")}.`,
      ),
    ).toBeInTheDocument();
  });

  it("does not carry a failed removal into the next opening", async () => {
    // The dialog content is mounted per opening, so the error from one attempt
    // is not sitting there when the operator opens it again.
    stubProject({ roleAssignments: [roleAssignment()] });
    server.use(
      http.delete(`${ROLE_ASSIGNMENTS_URL}/:id`, () =>
        HttpResponse.json(
          { code: "role_assignment.permission_denied", message: "not allowed" },
          { status: 403 },
        ),
      ),
    );
    await renderProject();

    const dialog = await openRemove("Maya Patel");
    await userEvent.click(dialog.getByRole("button", { name: "Remove access" }));
    expect(await screen.findByText("Not allowed")).toBeInTheDocument();

    await userEvent.click(dialog.getByRole("button", { name: "Cancel" }));
    await openRemove("Maya Patel");
    expect(screen.queryByText("Not allowed")).not.toBeInTheDocument();
  });

  it("reloads what is left when one of a row's role assignments fails to go", async () => {
    const { memberReads } = stubProject({
      // A live role and one that expired: removing access clears both role assignments.
      roleAssignments: [
        roleAssignment(),
        roleAssignment({ id: "asgn_2", role: "editor", expires_at: "2026-01-01T00:00:00Z" }),
      ],
    });
    server.use(
      http.delete(`${ROLE_ASSIGNMENTS_URL}/:id`, ({ params }) =>
        params.id === "asgn_2"
          ? HttpResponse.json(
              { code: "role_assignment.permission_denied", message: "not allowed" },
              { status: 403 },
            )
          : new HttpResponse(null, { status: 204 }),
      ),
    );
    await renderProject();

    const dialog = await openRemove("Maya Patel");
    const reads = memberReads.length;
    await userEvent.click(dialog.getByRole("button", { name: "Remove access" }));
    expect(await screen.findByText("Not allowed")).toBeInTheDocument();
    await waitFor(() => expect(memberReads.length).toBeGreaterThan(reads));
    expect(screen.queryByText("Access removed")).not.toBeInTheDocument();
    // The reload leaves the dialog and its error in place.
    expect(screen.getByText("Not allowed")).toBeInTheDocument();
  });

  it("takes a role assignment someone else revoked first as removed", async () => {
    stubProject({
      roleAssignments: [
        roleAssignment(),
        roleAssignment({ id: "asgn_2", role: "editor", expires_at: "2026-01-01T00:00:00Z" }),
      ],
    });
    server.use(
      http.delete(`${ROLE_ASSIGNMENTS_URL}/:id`, ({ params }) =>
        params.id === "asgn_2"
          ? HttpResponse.json(
              { code: "role_assignment.not_found", message: "no such role assignment" },
              { status: 404 },
            )
          : new HttpResponse(null, { status: 204 }),
      ),
    );
    await renderProject();

    const dialog = await openRemove("Maya Patel");
    await userEvent.click(dialog.getByRole("button", { name: "Remove access" }));
    expect(await screen.findByText("Access removed")).toBeInTheDocument();
    expect(screen.queryByText("No such role assignment")).not.toBeInTheDocument();
  });

  it("claims nothing when no delete went through, and reloads", async () => {
    // The server answers `role_assignment.not_found` to a viewer who lost the project
    // too, so the reload, not a toast, says what happened.
    const { memberReads } = stubProject({ roleAssignments: [roleAssignment()] });
    server.use(
      http.delete(`${ROLE_ASSIGNMENTS_URL}/:id`, () =>
        HttpResponse.json(
          { code: "role_assignment.not_found", message: "no such role assignment" },
          { status: 404 },
        ),
      ),
    );
    await renderProject();

    const dialog = await openRemove("Maya Patel");
    const reads = memberReads.length;
    await userEvent.click(dialog.getByRole("button", { name: "Remove access" }));
    await waitFor(() => expect(memberReads.length).toBeGreaterThan(reads));
    await waitFor(() => expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument());
    expect(screen.queryByText("Access removed")).not.toBeInTheDocument();
    expect(screen.queryByText("No such role assignment")).not.toBeInTheDocument();
  });

  it("keeps the row when the removal is cancelled", async () => {
    stubProject({ roleAssignments: [roleAssignment()] });
    const deleted = stubDeleteRoleAssignment();
    await renderProject();

    const dialog = await openRemove("Maya Patel");
    await userEvent.click(dialog.getByRole("button", { name: "Cancel" }));

    expect(deleted).toHaveLength(0);
    expect(screen.getByText("Maya Patel")).toBeInTheDocument();
  });

  it("says so when there is nobody to show", async () => {
    stubProject();
    await renderProject();

    await openMembers();
    expect(membersTable().getByText("No members yet")).toBeInTheDocument();
    expect(membersTable().queryByRole("table")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Invite member" })).toBeInTheDocument();
  });
});

describe("project settings nav", () => {
  it("lists Members among the project's Settings, not its screens", async () => {
    // Members is a page of the project's Settings (D40), not a list screen
    // beside Users: the project's list is not drawn while its Settings are.
    stubProject();
    await renderProject();

    const nav = await screen.findByRole("navigation", { name: "Project settings" });
    expect(within(nav).getByRole("link", { name: "Members" })).toBeInTheDocument();
    expect(screen.queryByRole("navigation", { name: "Primary" })).not.toBeInTheDocument();
  });
});
