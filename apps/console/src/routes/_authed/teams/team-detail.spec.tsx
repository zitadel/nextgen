import { RouterProvider, createMemoryHistory } from "@tanstack/react-router";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { scopedPath, TEST_PROJECT_ID } from "@/test/project-scope.fixture";
import { server } from "@/test/msw";
import { _setRuntimeForTesting } from "@/runtime/runtime";
import { createAppRouter } from "@/router";

// The `_authed` layout guards every screen behind `GET /sessions/me`
// (Console ADR 0003); mock the auth module so routes render as signed in.
vi.mock("@/auth/session", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/auth/session")>();
  const { makeTestSession } = await import("@/test/session.fixture");
  return { ...actual, fetchSession: vi.fn(async () => makeTestSession()) };
});

const TEAM_ID = "team_1";
const TEAM_URL = `http://localhost/api/v1/projects/:projectId/teams/${TEAM_ID}`;
const USERS_QUERY_URL = `*/api/v1/projects/:projectId/users/query`;

function team(overrides: Record<string, unknown> = {}) {
  return {
    id: TEAM_ID,
    name: "Acme Web",
    status: "active",
    created_at: "2026-07-08T09:00:00Z",
    updated_at: "2026-07-08T09:00:00Z",
    ...overrides,
  };
}

const USERS_PATH = `/teams/${TEAM_ID}/users`;
const SETTINGS_PATH = `/teams/${TEAM_ID}/settings`;
const USERS_URL = "http://localhost/api/v1/projects/:projectId/users";
const SCHEMAS_URL = "http://localhost/api/v1/projects/:projectId/schemas";

function user(id: string, display: string, metadata: Record<string, unknown> = {}) {
  return {
    id,
    display,
    identifier: `${id}@example.com`,
    metadata: { status: "active", lifecycle_owner_team_id: null, ...metadata },
  };
}

/** Answers `POST /users/query` and keeps each request's body. */
function stubUsers(answer: (body: Record<string, unknown>) => Response) {
  const bodies: Record<string, unknown>[] = [];
  server.use(
    http.get(TEAM_URL, () => HttpResponse.json(team())),
    http.post(USERS_QUERY_URL, async ({ request }) => {
      const body = (await request.json()) as Record<string, unknown>;
      bodies.push(body);
      return answer(body);
    }),
  );
  return bodies;
}

const denied = () => HttpResponse.json({ code: "user.permission_denied" }, { status: 403 });

async function renderDetail(path = USERS_PATH) {
  const router = createAppRouter({
    history: createMemoryHistory({ initialEntries: [scopedPath(path)] }),
  });
  render(<RouterProvider router={router} />);
  return router;
}

describe("team detail", () => {
  // The top bar's team switcher lists the project's teams beside the open one,
  // and the Users page reads its first page.
  beforeEach(() =>
    server.use(
      http.post("*/api/v1/projects/:project_id/teams/query", () =>
        HttpResponse.json({ teams: [team()] }),
      ),
      http.post(USERS_QUERY_URL, () => HttpResponse.json({ users: [] })),
    ),
  );

  it("renders the name, the id and the created date", async () => {
    server.use(http.get(TEAM_URL, () => HttpResponse.json(team())));
    await renderDetail();

    expect(await screen.findByRole("heading", { name: "Acme Web" })).toBeInTheDocument();
    expect(screen.getByText(TEAM_ID)).toBeInTheDocument();
    expect(screen.getByText("Team ID")).toBeInTheDocument();
    expect(screen.getByText("Created")).toBeInTheDocument();
  });

  it("shows the team's status beside its name", async () => {
    server.use(http.get(TEAM_URL, () => HttpResponse.json(team({ status: "deactivated" }))));
    await renderDetail();

    // The status sits on the detail as well as the list, in the list's word.
    await screen.findByRole("heading", { name: "Acme Web" });
    expect(screen.getByText("Inactive")).toBeInTheDocument();
  });

  it("leaves out the primary domain the API does not carry", async () => {
    server.use(http.get(TEAM_URL, () => HttpResponse.json(team())));
    await renderDetail();
    await screen.findByRole("heading", { name: "Acme Web" });

    // The design draws a `PRIMARY DOMAIN` cell, but no domain field exists on
    // `team-response`. An empty labelled cell would read as "this team has no
    // domain" rather than "the API cannot say".
    expect(screen.queryByText(/primary domain/i)).not.toBeInTheDocument();
  });

  it("keeps Save disabled until the name changes", async () => {
    server.use(http.get(TEAM_URL, () => HttpResponse.json(team())));
    await renderDetail(SETTINGS_PATH);

    const field = await screen.findByLabelText("Team name");
    expect(screen.getByRole("heading", { name: "Team details" })).toBeInTheDocument();
    const save = screen.getByRole("button", { name: "Save" });
    expect(save).toBeDisabled();

    await userEvent.type(field, " Ltd");
    expect(save).toBeEnabled();
  });

  it("saves the new name through PATCH", async () => {
    const patched: unknown[] = [];
    server.use(
      http.get(TEAM_URL, () => HttpResponse.json(team())),
      http.patch(TEAM_URL, async ({ request }) => {
        patched.push(await request.json());
        return HttpResponse.json(team({ name: "Acme Group" }));
      }),
    );
    await renderDetail(SETTINGS_PATH);

    const field = await screen.findByLabelText("Team name");
    await userEvent.clear(field);
    await userEvent.type(field, "Acme Group");
    await userEvent.click(screen.getByRole("button", { name: "Save" }));

    // `name` is the only property `PATCH /teams/{team_id}` accepts.
    expect(patched).toEqual([{ name: "Acme Group" }]);
  });

  it("renames the team in the top bar's switcher too", async () => {
    let name = "Acme Web";
    server.use(
      http.get(TEAM_URL, () => HttpResponse.json(team({ name }))),
      http.post("*/api/v1/projects/:project_id/teams/query", () =>
        HttpResponse.json({ teams: [team({ name })] }),
      ),
      http.patch(TEAM_URL, async ({ request }) => {
        name = ((await request.json()) as { name: string }).name;
        return HttpResponse.json(team({ name }));
      }),
    );
    await renderDetail(SETTINGS_PATH);

    const switcher = await screen.findByRole("button", { name: "Switch team" });
    await waitFor(() => expect(switcher).toHaveTextContent("Acme Web"));

    const field = await screen.findByLabelText("Team name");
    await userEvent.clear(field);
    await userEvent.type(field, "Acme Group");
    await userEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => expect(switcher).toHaveTextContent("Acme Group"));
  });

  it("lands on Users, and lists the team's pages under a way back to Teams", async () => {
    server.use(http.get(TEAM_URL, () => HttpResponse.json(team())));
    const router = await renderDetail(`/teams/${TEAM_ID}`);

    const nav = within(await screen.findByRole("navigation", { name: "Team" }));
    await waitFor(() => expect(router.state.resolvedLocation?.pathname).toBe(USERS_PATH));
    // The selected project comes along.
    expect(router.state.resolvedLocation?.search).toMatchObject({ project: TEST_PROJECT_ID });
    expect(nav.getByRole("link", { name: "Team: back to Teams" })).toHaveAttribute(
      "href",
      scopedPath("/teams"),
    );
    expect(nav.getAllByRole("link").map((link) => link.textContent?.trim())).toEqual([
      "Team",
      "Users",
      "Team settings",
    ]);
    expect(nav.getByRole("link", { name: "Users" })).toHaveAttribute("data-active", "true");
    expect(nav.getByRole("link", { name: "Team settings" })).toHaveAttribute(
      "data-active",
      "false",
    );
    // The project's own list is a step back up.
    expect(screen.queryByRole("link", { name: "Login flows" })).not.toBeInTheDocument();

    await userEvent.click(nav.getByRole("link", { name: "Team settings" }));
    await waitFor(() => expect(router.state.resolvedLocation?.pathname).toBe(SETTINGS_PATH));
    expect(await screen.findByLabelText("Team name")).toBeInTheDocument();
    // The header stays.
    expect(screen.getByRole("heading", { name: "Acme Web" })).toBeInTheDocument();
    expect(nav.getByRole("link", { name: "Users" })).toHaveAttribute("data-active", "false");
    expect(nav.getByRole("link", { name: "Team settings" })).toHaveAttribute("data-active", "true");
  });

  it("lists the team's members on its Users page, each with their lifecycle owner", async () => {
    const bodies = stubUsers(() =>
      HttpResponse.json({
        users: [
          user("user_1", "Ada Lovelace"),
          user("user_2", "Grace Hopper", {
            lifecycle_owner_team_id: "team_2",
            lifecycle_owner_team: { id: "team_2", name: "Acme Ops" },
          }),
        ],
      }),
    );
    await renderDetail(USERS_PATH);

    expect(await screen.findByRole("link", { name: "Ada Lovelace" })).toHaveAttribute(
      "href",
      scopedPath("/users/user_1"),
    );
    expect(screen.getByRole("tab", { name: "Members" })).toHaveAttribute("aria-selected", "true");
    expect(screen.getByRole("columnheader", { name: "Lifecycle owner" })).toBeInTheDocument();
    expect(screen.getByText("Self-owned")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Acme Ops" })).toHaveAttribute(
      "href",
      scopedPath("/teams/team_2"),
    );
    // Membership is the `team_id` filter, with the owning teams embedded.
    expect(bodies).toEqual([
      expect.objectContaining({
        filter: [{ field: "team_id", operation: "equals", value: TEAM_ID }],
        expand: ["lifecycle_owner_team"],
      }),
    ]);
  });

  it("opens a member from the row's empty space", async () => {
    server.use(
      http.get("*/api/v1/projects/:projectId/users/user_1", () =>
        HttpResponse.json({ id: "user_1", attributes: {} }),
      ),
      // The detail the row opens reads these; this spec only checks where it lands.
      http.get("*/api/v1/projects/:projectId/users/user_1/:section", () => HttpResponse.json({})),
    );
    stubUsers(() => HttpResponse.json({ users: [user("user_1", "Ada Lovelace")] }));
    const router = await renderDetail(USERS_PATH);

    const row = (await screen.findByRole("link", { name: "Ada Lovelace" })).closest("tr");
    await userEvent.click(within(row as HTMLElement).getByText("Active"));
    await waitFor(() => expect(router.state.resolvedLocation?.pathname).toBe("/users/user_1"));
  });

  it("asks for the users the team owns when the switch is set to Owned", async () => {
    const bodies = stubUsers((body) => {
      const [filter] = body.filter as { field: string }[];
      return HttpResponse.json({
        users:
          filter?.field === "lifecycle_owner_team_id"
            ? [user("user_3", "Alan Turing", { lifecycle_owner_team_id: TEAM_ID })]
            : [user("user_1", "Ada Lovelace")],
      });
    });
    const router = await renderDetail(USERS_PATH);

    await userEvent.click(await screen.findByRole("tab", { name: "Owned" }));

    expect(await screen.findByRole("link", { name: "Alan Turing" })).toBeInTheDocument();
    expect(screen.getByText("This team")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Ada Lovelace" })).not.toBeInTheDocument();
    expect(bodies.at(-1)).toEqual(
      expect.objectContaining({
        filter: [{ field: "lifecycle_owner_team_id", operation: "equals", value: TEAM_ID }],
      }),
    );
    // The switch picks the query, so it is in the URL.
    expect(router.state.resolvedLocation?.search).toMatchObject({ relation: "owned" });
  });

  it("reads the relation a link names", async () => {
    stubUsers(() => HttpResponse.json({ users: [] }));
    await renderDetail(`${USERS_PATH}?relation=owned`);

    expect(
      await screen.findByRole("heading", { name: "No team-owned users yet" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: "Owned" })).toHaveAttribute("aria-selected", "true");
  });

  it("shows an owning team by its id when the caller may not read teams", async () => {
    const bodies = stubUsers((body) =>
      body.expand
        ? denied()
        : HttpResponse.json({
            users: [user("user_2", "Grace Hopper", { lifecycle_owner_team_id: "team_2" })],
          }),
    );
    await renderDetail(USERS_PATH);

    expect(await screen.findByRole("link", { name: "team_2" })).toBeInTheDocument();
    // Refused with the expansion, served without it.
    expect(bodies.map((body) => "expand" in body)).toEqual([true, false]);
  });

  it.each([
    { path: USERS_PATH, refusal: "You don't have permission to view this team's members." },
    {
      path: `${USERS_PATH}?relation=owned`,
      refusal: "You don't have permission to view the users this team owns.",
    },
  ])("keeps the toolbar when a list may not be read: $refusal", async ({ path, refusal }) => {
    stubUsers(denied);
    await renderDetail(path);

    expect(await screen.findByRole("heading", { name: "Access restricted" })).toBeInTheDocument();
    expect(screen.getByText(refusal)).toBeInTheDocument();
    expect(screen.getAllByRole("tab")).toHaveLength(2);
    expect(screen.getByRole("button", { name: "Add user" })).toBeInTheDocument();
  });

  it.each([
    { relation: "members", path: USERS_PATH, field: "Team", param: "team_id" },
    {
      relation: "owned",
      path: `${USERS_PATH}?relation=owned`,
      field: "Lifecycle owner",
      param: "lifecycle_owner_team_id",
    },
  ])(
    "adds a user to the team's $relation, and stays on them",
    async ({ relation, path, field, param }) => {
      stubUsers(() => HttpResponse.json({ users: [] }));
      let created: { url: URL; body: unknown } | undefined;
      server.use(
        http.get(SCHEMAS_URL, () =>
          HttpResponse.json({
            schemas: [
              {
                id: "sch_minimal",
                schema: {
                  title: "Minimal",
                  kind: "user-schema",
                  objectType: "human-user",
                  required: ["email"],
                  properties: { email: { type: "string", format: "email" } },
                },
                metadata: { created_at: "2026-07-01T00:00:00Z" },
              },
            ],
          }),
        ),
        http.post(USERS_URL, async ({ request }) => {
          created = { url: new URL(request.url), body: await request.json() };
          return HttpResponse.json({ id: "user_9" }, { status: 201 });
        }),
      );
      const router = await renderDetail(path);

      await userEvent.click(await screen.findByRole("button", { name: "Add user" }));
      // Owned opens the drawer; Members asks first which user is meant.
      if (relation === "members") {
        await userEvent.click(await screen.findByRole("menuitem", { name: "Create new user" }));
      }
      // The team is shown, and is not a choice.
      // By role: the sidebar's list is labelled Team too.
      const teamField = await screen.findByRole("textbox", { name: field });
      expect(teamField).toHaveValue("Acme Web");
      expect(teamField).toBeDisabled();
      await userEvent.type(await screen.findByLabelText("Email"), "maya@acme.com");
      await userEvent.click(screen.getByRole("button", { name: "Add user" }));

      await waitFor(() => expect(created).toBeDefined());
      // One parameter names the team: the server makes an owned user a member.
      expect(Object.fromEntries(created?.url.searchParams ?? [])).toEqual({ [param]: TEAM_ID });
      expect(created?.body).toEqual({
        schema: "sch_minimal",
        attributes: { email: "maya@acme.com" },
      });
      // The new user is in the relation on screen, so the page stays on it.
      await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
      expect(router.state.resolvedLocation?.search.relation).toBe(
        relation === "owned" ? "owned" : undefined,
      );
    },
  );

  /**
   * Answers the members read with `members()` and every other users read, the
   * picker's, with the project's users.
   */
  function stubMembers(members: () => unknown[], projectUsers: unknown[] = []) {
    return stubUsers((body) => {
      const filter = (body.filter ?? []) as { field: string }[];
      return HttpResponse.json({
        users: filter.some(({ field }) => field === "team_id") ? members() : projectUsers,
      });
    });
  }

  /** Opens the Members menu's dialog for a user the project already has. */
  async function openAddExistingUser() {
    await userEvent.click(await screen.findByRole("button", { name: "Add user" }));
    await userEvent.click(await screen.findByRole("menuitem", { name: "Add existing user" }));
    return within(await screen.findByRole("dialog", { name: "Add existing user" }));
  }

  it("adds an existing user of the project as a member, and lists them", async () => {
    const katherine = user("user_5", "Katherine Johnson");
    let added: unknown;
    const bodies = stubMembers(() => (added ? [katherine] : []), [katherine]);
    server.use(
      http.post(`${TEAM_URL}/memberships`, async ({ request }) => {
        added = await request.json();
        return HttpResponse.json({ team_id: TEAM_ID, user_id: "user_5", status: "active" });
      }),
    );
    await renderDetail(USERS_PATH);

    const dialog = await openAddExistingUser();
    const submit = dialog.getByRole("button", { name: "Add member" });
    expect(submit).toBeDisabled();

    await userEvent.click(dialog.getByRole("combobox", { name: "User" }));
    // What is typed is the server's search, as on the Users list.
    await userEvent.type(screen.getByPlaceholderText("Search by email or username"), "kat");
    await waitFor(() =>
      expect(bodies.at(-1)?.filter).toEqual([
        { field: "identifier", operation: "starts_with", value: "kat" },
      ]),
    );
    await userEvent.click(await screen.findByRole("option", { name: /Katherine Johnson/ }));
    await userEvent.click(submit);

    await waitFor(() => expect(added).toEqual({ user_id: "user_5" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
    expect(await screen.findByRole("link", { name: "Katherine Johnson" })).toBeInTheDocument();
  });

  it("hands focus back to Add user when its dialog or drawer closes", async () => {
    stubMembers(() => []);
    server.use(http.get(SCHEMAS_URL, () => HttpResponse.json({ schemas: [] })));
    await renderDetail(USERS_PATH);

    for (const item of ["Add existing user", "Create new user"]) {
      await userEvent.click(await screen.findByRole("button", { name: "Add user" }));
      await userEvent.click(await screen.findByRole("menuitem", { name: item }));
      await screen.findByRole("dialog");
      await userEvent.keyboard("{Escape}");
      await waitFor(() => expect(screen.getByRole("button", { name: "Add user" })).toHaveFocus());
    }
  });

  it("leaves the team's members out of the Add existing user picker", async () => {
    const membership = (id: string, status: string) => ({
      teams: [{ id, name: "A team", membership_status: status }],
    });
    const bodies = stubMembers(
      () => [],
      [
        { ...user("user_1", "Ada Lovelace"), ...membership(TEAM_ID, "active") },
        { ...user("user_2", "Grace Hopper"), ...membership("team_2", "active") },
        // An invite is no membership yet: the Members list leaves it out too.
        { ...user("user_3", "Alan Turing"), ...membership(TEAM_ID, "pending") },
      ],
    );
    await renderDetail(USERS_PATH);

    const dialog = await openAddExistingUser();
    await userEvent.click(dialog.getByRole("combobox", { name: "User" }));

    expect(await screen.findByRole("option", { name: /Grace Hopper/ })).toBeInTheDocument();
    expect(screen.getByRole("option", { name: /Alan Turing/ })).toBeInTheDocument();
    expect(screen.queryByRole("option", { name: /Ada Lovelace/ })).not.toBeInTheDocument();
    // The teams ride on the search's own read.
    expect(bodies.at(-1)).toEqual(expect.objectContaining({ expand: ["teams"] }));
  });

  it("says so when everyone the search found is already a member", async () => {
    stubMembers(
      () => [],
      [
        {
          ...user("user_1", "Ada Lovelace"),
          teams: [{ id: TEAM_ID, name: "Acme Web", membership_status: "active" }],
        },
      ],
    );
    await renderDetail(USERS_PATH);

    const dialog = await openAddExistingUser();
    await userEvent.click(dialog.getByRole("combobox", { name: "User" }));

    expect(
      await screen.findByText("Everyone found is already a member. Search for someone else."),
    ).toBeInTheDocument();
  });

  it("removes a member after a confirmation that the account stays", async () => {
    let removed = false;
    stubMembers(() => (removed ? [] : [user("user_1", "Ada Lovelace")]));
    server.use(
      http.delete(`${TEAM_URL}/memberships/user_1`, () => {
        removed = true;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    await renderDetail(USERS_PATH);

    await userEvent.click(await screen.findByRole("button", { name: "Actions for Ada Lovelace" }));
    await userEvent.click(await screen.findByRole("menuitem", { name: "Remove" }));
    const dialog = within(
      await screen.findByRole("alertdialog", { name: "Remove from Acme Web?" }),
    );
    expect(
      dialog.getByText("Ada Lovelace loses the roles this team gives. Their account stays active."),
    ).toBeInTheDocument();
    expect(removed).toBe(false);
    await userEvent.click(dialog.getByRole("button", { name: "Remove" }));

    expect(await screen.findByRole("heading", { name: "No members yet" })).toBeInTheDocument();
    expect(removed).toBe(true);
  });

  it("shows the server's refusal to remove a project owner's last member", async () => {
    stubMembers(() => [user("user_1", "Ada Lovelace")]);
    const message = "Acme Web owns project Acme and has no other member.";
    server.use(
      http.delete(`${TEAM_URL}/memberships/user_1`, () =>
        HttpResponse.json({ code: "proj.last_owner", message }, { status: 409 }),
      ),
    );
    await renderDetail(USERS_PATH);

    await userEvent.click(await screen.findByRole("button", { name: "Actions for Ada Lovelace" }));
    await userEvent.click(await screen.findByRole("menuitem", { name: "Remove" }));
    const dialog = within(await screen.findByRole("alertdialog"));
    await userEvent.click(dialog.getByRole("button", { name: "Remove" }));

    // The dialog stays open on the API's own words (ADR 030), the member listed.
    expect(await dialog.findByText(message)).toBeInTheDocument();
    // `hidden`: the open dialog hides the page behind it from the tree.
    expect(screen.getByRole("link", { name: "Ada Lovelace", hidden: true })).toBeInTheDocument();
  });

  it("offers no existing user and no removal on the users the team owns", async () => {
    stubUsers(() =>
      HttpResponse.json({
        users: [user("user_3", "Alan Turing", { lifecycle_owner_team_id: TEAM_ID })],
      }),
    );
    await renderDetail(`${USERS_PATH}?relation=owned`);

    await screen.findByRole("link", { name: "Alan Turing" });
    // No endpoint changes a lifecycle owner, so Owned only creates users.
    expect(screen.getByRole("button", { name: "Add user" })).not.toHaveAttribute(
      "aria-haspopup",
      "menu",
    );
    expect(screen.queryByRole("button", { name: /^Actions for/ })).not.toBeInTheDocument();
  });
});

describe("a platform team's default region", () => {
  const CELLS = [
    { id: "eu1", jurisdiction: "eu", default: true },
    { id: "us1", jurisdiction: "us", default: false },
  ];
  const PLATFORM_TEAM_URL = `*/api/v1/platform/teams/${TEAM_ID}`;

  /**
   * Opens the team as one of the platform's: the selected project is the
   * platform project, whose requests the console sends to `/platform`.
   */
  function onThePlatform(residencies: unknown[], teamOverrides: Record<string, unknown> = {}) {
    _setRuntimeForTesting({
      mode: "standalone",
      console_project_id: "proj_test",
      platform_project_id: "proj_test",
    });
    const patched: unknown[] = [];
    server.use(
      http.get("*/api/v1/projects/proj_test", () =>
        HttpResponse.json({
          id: "proj_test",
          name: "Platform",
          origins: [],
          created_at: "2026-07-08T09:00:00Z",
          updated_at: "2026-07-08T09:00:00Z",
        }),
      ),
      http.post("*/api/v1/projects/:project_id/teams/query", () =>
        HttpResponse.json({ teams: [team()] }),
      ),
      http.get(TEAM_URL, () => HttpResponse.json(team(teamOverrides))),
      http.get("*/api/v1/platform/residencies", () => HttpResponse.json({ residencies })),
      http.patch(PLATFORM_TEAM_URL, async ({ request }) => {
        patched.push(await request.json());
        return HttpResponse.json(team({ default_residency: "us1" }));
      }),
    );
    return patched;
  }

  it("starts from the platform's default cell when the team names none", async () => {
    onThePlatform(CELLS);
    await renderDetail(SETTINGS_PATH);

    expect(await screen.findByRole("combobox", { name: "Region" })).toHaveTextContent("eu1 (EU)");
  });

  it("shows the region the team names", async () => {
    onThePlatform(CELLS, { default_residency: "us1" });
    await renderDetail(SETTINGS_PATH);

    expect(await screen.findByRole("combobox", { name: "Region" })).toHaveTextContent("us1 (US)");
  });

  it("saves the chosen region through updatePlatformTeam", async () => {
    const patched = onThePlatform(CELLS);
    const user = userEvent.setup();
    await renderDetail(SETTINGS_PATH);
    await user.click(await screen.findByRole("combobox", { name: "Region" }));
    await user.click(await screen.findByRole("option", { name: "us1 (US)" }));

    await user.click(within(regionCard()).getByRole("button", { name: "Save" }));

    await waitFor(() => expect(patched).toEqual([{ default_residency: "us1" }]));
  });

  it("is not offered without cells", async () => {
    onThePlatform([]);
    await renderDetail(SETTINGS_PATH);
    await screen.findByRole("heading", { name: "Team details" });

    expect(screen.queryByRole("heading", { name: "Default region" })).not.toBeInTheDocument();
  });

  it("is not offered on a project's team", async () => {
    server.use(
      http.get(TEAM_URL, () => HttpResponse.json(team())),
      http.post("*/api/v1/projects/:project_id/teams/query", () =>
        HttpResponse.json({ teams: [team()] }),
      ),
      http.get("*/api/v1/platform/residencies", () => HttpResponse.json({ residencies: CELLS })),
    );
    await renderDetail(SETTINGS_PATH);
    await screen.findByRole("heading", { name: "Team details" });

    expect(screen.queryByRole("heading", { name: "Default region" })).not.toBeInTheDocument();
  });

  /** The card the region is chosen in. */
  function regionCard(): HTMLElement {
    const heading = screen.getByRole("heading", { name: "Default region" });
    const card = heading.closest<HTMLElement>('[data-slot="card"]');
    if (!card) throw new Error("the region card has no card");
    return card;
  }
});
