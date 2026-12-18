import { expect, test } from "@zitadel/testing/playwright";

import { assignProjectAdmin, withErrorBody } from "../support/api";
import { ERROR_BOUNDARY_TITLE } from "../support/copy";
import { expectNoErrorBoundary, openAddTeam, uniqueName } from "../support/screens";
import { completeLogin, signIn } from "../support/sign-in";

test("shows the bootstrapped project in the list and detail views", async ({
  page,
  zitadel,
  seed,
}) => {
  // The dev server includes the router devtools, which unit tests and the
  // production build omit. Catch incompatible router/devtools dependencies.
  const pageErrors: string[] = [];
  page.on("pageerror", (error) => pageErrors.push(error.message));

  // The list is the projects this person can act on (`GET /users/me/projects`),
  // so the operator needs a role assignment on the project before it shows up — being
  // able to sign in to it is not access to it.
  const operator = await seed.user();
  await signIn(page, zitadel, operator);

  // The pill reads the same query, with the session cookie alone.
  await expect(page.getByRole("button", { name: "Switch project" })).not.toHaveText("No projects");

  await page.goto("/projects");
  await expect(page.getByRole("heading", { name: "Projects", exact: true })).toBeVisible();

  // The directory lists name and creation date. A row opens the project —
  // selects it and lands on its Overview (D35) — and the project's Settings,
  // in the sidebar that selection fills, open on General (D40).
  const projectLink = page.getByRole("table").getByRole("link").first();
  await expect(projectLink).toBeVisible();
  await projectLink.click();

  await expect(page).toHaveURL(new RegExp(`/\\?project=${zitadel.handle.projectId}$`));
  // Each card reads on its own, so a refused read would show in the card
  // rather than as the error boundary: both cards are what proves the reads.
  await expect(page.getByRole("region", { name: "Production" })).toBeVisible();
  await expect(page.getByRole("region", { name: "Recent activity" })).toBeVisible();
  // The header cuts a long id in the middle; its full value is the title.
  await expect(page.getByTitle(zitadel.handle.projectId, { exact: true })).toBeVisible();
  await expectNoErrorBoundary(page);
  await page
    .getByRole("navigation", { name: "Primary" })
    .getByRole("link", { name: "Project settings" })
    .click();
  await expect(page).toHaveURL(
    new RegExp(`/project/general\\?project=${zitadel.handle.projectId}$`),
  );
  // The header cuts a long id in the middle; its full value is the title.
  await expect(page.getByTitle(zitadel.handle.projectId, { exact: true })).toBeVisible();
  await expectNoErrorBoundary(page);
  expect(pageErrors).toEqual([]);
});

test("searches the projects on the server", async ({ page, zitadel, seed }) => {
  // The unit specs stub the read, so only a live server proves the search
  // reaches it: a query parameter the server does not know is dropped without
  // an error, and the whole list would come back instead.
  await signIn(page, zitadel, await seed.user());
  const { name } = await zitadel.api.getProject(zitadel.handle.projectId);
  // A prefix, in another case: the rename spec appends to the name while it
  // runs, and the match ignores case.
  const needle = name.slice(0, Math.ceil(name.length / 2)).toUpperCase();

  const searched = page.waitForRequest((request) => {
    const url = new URL(request.url());
    return (
      url.pathname === "/api/v1/platform/users/me/projects" && url.searchParams.has("name_contains")
    );
  });
  await page.goto(`/projects?q=${encodeURIComponent(needle)}`);
  expect(new URL((await searched).url()).searchParams.get("name_contains")).toBe(needle);
  await expect(page.getByRole("table").getByRole("link")).toHaveAttribute(
    "href",
    new RegExp(`project=${zitadel.handle.projectId}`),
  );

  const nothing = `no-such-project-${crypto.randomUUID()}`;
  await page.goto(`/projects?q=${nothing}`);
  await expect(page.getByText(`No projects match “${nothing}”.`)).toBeVisible();
  await expectNoErrorBoundary(page);
});

test("shows a seeded user in the list and detail views", async ({ page, zitadel, seed }) => {
  const user = await seed.user();
  await signIn(page, zitadel, user);

  await page.goto("/users");
  await expect(page.getByRole("heading", { name: "Users", exact: true })).toBeVisible();

  const userLink = page.getByRole("link", { name: user.email, exact: true });
  await expect(userLink).toBeVisible();
  await userLink.click();

  // The selected project rides along on every link (`?project=`).
  await expect(page).toHaveURL(new RegExp(`/users/${user.id}\\?project=`));
  await expect(page.getByRole("heading", { name: user.email, exact: true })).toBeVisible();
  await expect(page.getByTitle(user.id, { exact: true })).toBeVisible();
  await expectNoErrorBoundary(page);
});

test("draws the sign-in card under the logo, with no line or mark of the widget's", async ({
  page,
}) => {
  await page.goto("/login");

  await expect(page.getByRole("img", { name: "Zitadel" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();
  // Both are the widget's own, hidden from outside it: only a browser shows
  // whether the texts and the `::part` rule reach it.
  await expect(page.getByText("Enter your email to continue")).toHaveCount(0);
  await expect(page.getByRole("link", { name: "Secured with Zitadel" })).toBeHidden();

  // The card's heading follows the visitor to sign-up.
  await page.getByRole("link", { name: "Sign up" }).click();
  await expect(page.getByRole("heading", { name: "Create account", exact: true })).toBeVisible();
});

test("keeps the project credential out of browser requests and resources", async ({
  page,
  zitadel,
  seed,
}) => {
  // Sign in first (Console ADR 0003): the resource pages sit behind the auth
  // guard, and the login exchange itself must not leak the project secret
  // either — the listener below starts before any navigation under test.
  await signIn(page, zitadel, await seed.user());

  const inspectedResponses: Array<Promise<string | undefined>> = [];
  page.on("response", (response) => {
    const contentType = response.headers()["content-type"] ?? "";
    const textual =
      contentType.includes("html") ||
      contentType.includes("css") ||
      contentType.includes("javascript") ||
      contentType.includes("json");
    if (!textual) return;

    inspectedResponses.push(
      response
        .text()
        .then((body) => (body.includes(zitadel.handle.projectSecret) ? response.url() : undefined))
        .catch(() => undefined),
    );
  });

  // The Projects screen's own read. It is session-authenticated, so the browser
  // request carries no bearer — and the proxy adding one on the way through
  // must not show up here either.
  const responsePromise = page.waitForResponse(
    (response) => new URL(response.url()).pathname === "/api/v1/platform/users/me/projects",
  );

  await page.goto("/projects");
  const response = await responsePromise;

  expect(response.request().headers().authorization).toBeUndefined();
  expect(response.ok()).toBe(true);
  await expect(page.getByRole("heading", { name: "Projects", exact: true })).toBeVisible();

  const leakedResources = (await Promise.all(inspectedResponses)).filter(
    (url): url is string => url !== undefined,
  );
  expect(leakedResources).toEqual([]);
  expect((await page.content()).includes(zitadel.handle.projectSecret)).toBe(false);
});

test("shows the status the API stamped on a seeded user", async ({ page, zitadel, seed }) => {
  // The Status column reads `metadata.status`, which the API only started
  // returning recently. Asserted against a real instance rather than a stub so
  // the column is proven against the shape the server actually sends.
  const user = await seed.user();
  await signIn(page, zitadel, user);

  await page.goto("/users");
  const row = page.getByRole("row").filter({ hasText: user.email });
  await expect(row.getByText("Active", { exact: true })).toBeVisible();
});

test("lists a colleague's admin role, lets them in, and takes it away", async ({
  browser,
  baseURL,
  page,
  zitadel,
  seed,
}) => {
  // A colleague's role assignment against a live backend: it shows up in the list with
  // their resolved identity, opens the project to them, and is revoked again
  // from their row. Asserted here rather than only over stubs because the
  // revoke and the read that resolves the person are server behaviour, and the
  // unit specs prove only what the console does with them.
  //
  // The list alone would pass with a role assignment that opens nothing, so the
  // colleague's own session is what decides: refused before the role assignment, able to
  // change the project with it, refused again once it is revoked. The console
  // gives access by invitation (ADR 086), which needs a platform project; this
  // lane runs without one, so the role assignment is written through the API, and the
  // journey's claim suite proves the invitation itself.
  //
  // Members live in the project's Settings (#1238). The operator needs access to the
  // project to open it — a seeded user can sign in but holds no role assignment.
  const operator = await seed.user();
  const colleague = await seed.user();
  const teamsUrl = `/teams?project=${zitadel.handle.projectId}`;

  // The colleague signs in without the role assignment `signIn` writes, in a context of
  // their own: one cookie jar holds one session.
  const colleagueContext = await browser.newContext({ baseURL });
  try {
    const colleaguePage = await colleagueContext.newPage();
    await completeLogin(colleaguePage, colleague);
    await colleaguePage.goto(teamsUrl);
    await expect(colleaguePage.getByText(ERROR_BOUNDARY_TITLE)).toBeVisible();

    await signIn(page, zitadel, operator);
    await page.goto(`/projects/${zitadel.handle.projectId}`);
    await page
      .getByRole("navigation", { name: "Project settings" })
      .getByRole("link", { name: "Members" })
      .click();
    await expect(page.getByRole("region", { name: "Members" })).toBeVisible();

    // The operator's own role assignment (the one `signIn` wrote) comes back as their
    // row, marked as theirs.
    const own = page.getByRole("row").filter({ hasText: operator.email });
    await expect(own.getByText("You", { exact: true })).toBeVisible();
    await expect(own.getByText("Admin", { exact: true })).toBeVisible();

    await assignProjectAdmin(zitadel, colleague.id);
    await page.reload();

    // The role assignment comes back from the list read as the colleague's own row.
    const row = page.getByRole("row").filter({ hasText: colleague.email });
    await expect(row).toBeVisible();
    await expect(row.getByText("Admin", { exact: true })).toBeVisible();

    // With the role assignment the colleague's session can write to the project, not only
    // read it: the team comes back from the list read after `POST /teams`.
    await colleaguePage.reload();
    await expect(colleaguePage.getByRole("heading", { name: "Teams", exact: true })).toBeVisible();
    const team = uniqueName("granted");
    const addTeam = await openAddTeam(colleaguePage);
    await addTeam.name.fill(team);
    await addTeam.submit.click();
    await expect(addTeam.drawer).toBeHidden();
    await expect(colleaguePage.getByRole("link", { name: team, exact: true })).toBeVisible();
    await expectNoErrorBoundary(colleaguePage);

    await row.getByRole("button", { name: `Actions for ${colleague.email}` }).click();
    await page.getByRole("menuitem", { name: "Remove access" }).click();
    const confirm = page.getByRole("alertdialog");
    await confirm.getByRole("button", { name: "Remove access", exact: true }).click();

    // Gone from the list, which leaves the instance as this test found it.
    await expect(page.getByRole("row").filter({ hasText: colleague.email })).toHaveCount(0);
    await expectNoErrorBoundary(page);

    // And the colleague loses the project with the role assignment: the screen they just
    // wrote from is refused on its next load.
    await colleaguePage.reload();
    await expect(colleaguePage.getByText(ERROR_BOUNDARY_TITLE)).toBeVisible();
  } finally {
    await colleagueContext.close();
  }
});

test("lists a team's role assignment as the team's own row, and revokes it from there", async ({
  page,
  zitadel,
  seed,
}) => {
  // A role assignment to a team is a row of its own, the team's (#2857). Asserted
  // against a real instance because which read carries the team, and that
  // `DELETE /role_assignments/{role_assignment_id}` takes the team's role assignment without touching the
  // operator's own, are server behaviour.
  const operator = await seed.user();
  const projectId = zitadel.handle.projectId;
  const team = await withErrorBody(
    zitadel.api.createTeam(projectId, { name: uniqueName("granted-team") }),
  );
  let assignmentId: string | undefined;
  try {
    const assignment = await withErrorBody(
      zitadel.api.createRoleAssignment(projectId, { team: { team_id: team.id }, role: "admin" }),
    );
    // The create answers 201 with the role assignment; its id is what the teardown revokes.
    if (assignment && typeof assignment === "object" && "id" in assignment)
      assignmentId = assignment.id;

    await signIn(page, zitadel, operator);
    await page.goto(`/projects/${projectId}`);
    await page
      .getByRole("navigation", { name: "Project settings" })
      .getByRole("link", { name: "Members" })
      .click();
    const row = page.getByRole("row").filter({ hasText: team.name });
    await expect(row.getByText("Admin", { exact: true })).toBeVisible();
    await expect(row.getByText("Team", { exact: true })).toBeVisible();

    await row.getByRole("button", { name: `Actions for ${team.name}` }).click();
    await page.getByRole("menuitem", { name: "Remove access" }).click();
    const confirm = page.getByRole("alertdialog");
    // A team nobody is listed in, so the copy names the team alone.
    await expect(confirm.getByText(`${team.name} will lose access to this project.`)).toBeVisible();
    await confirm.getByRole("button", { name: "Remove access", exact: true }).click();

    await expect(page.getByRole("row").filter({ hasText: team.name })).toHaveCount(0);
    // The operator's own role assignment is untouched.
    await expect(
      page.getByRole("row").filter({ hasText: operator.email }).getByText("You", { exact: true }),
    ).toBeVisible();
    await expectNoErrorBoundary(page);
  } finally {
    // Leaves the instance as found: the Teams screens read the same project,
    // and `DELETE /teams/{id}` leaves the team's role assignments behind, which would
    // come back as an id-only team row on later runs.
    if (assignmentId)
      await zitadel.api.deleteRoleAssignment(projectId, assignmentId).catch(() => undefined);
    await zitadel.api.deactivateTeam(projectId, team.id).catch(() => undefined);
  }
});
