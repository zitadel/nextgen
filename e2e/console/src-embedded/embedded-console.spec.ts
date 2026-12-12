import { expect, test } from "@zitadel/testing/playwright";

import { withErrorBody } from "../support/api";
import { recordPolicyViolations } from "../support/policy";
import { openAddTeam, uniqueName } from "../support/screens";
import { EMBEDDED_LOGIN_URL, signIn } from "../support/sign-in";

/**
 * The console as the Go binary serves it (Console ADR 0002 §4).
 *
 * Everything here is ordinary console behaviour that the other two suites
 * already appear to cover. The difference is the server: this one is the
 * built binary, serving the SPA out of `internal/staticui/console` and the
 * ogen API under `/api/v1`, with no proxy in between. That makes the
 * console's API base a real claim about a real routing table instead of a
 * string nobody checks — the claim that once shipped wrong, as `/api/*`
 * against a mux that served the API at the root.
 *
 * Keep the assertions here about *reaching the API*. Console features belong
 * in `src-real/`, which runs the same screens through the Vite dev proxy.
 */

test("serves the console's favicons from the binary", async ({ request }) => {
  const response = await request.get("/ui/console/favicons/dark/favicon-32x32.png");
  expect(response.ok()).toBe(true);
  // The handler's SPA fallback answers an unknown path with index.html and a 200.
  expect(response.headers()["content-type"]).toBe("image/png");
});

test("signs in end to end against the embedded API", async ({ page, seed }) => {
  const user = await seed.user();
  // The binary sends the console's policies with every page of it; the
  // sign-in and the shell break neither.
  const violations = await recordPolicyViolations(page);

  await page.goto("/ui/console/");

  // The guard's `GET /platform/sessions/me` has to reach the API to answer 401; a
  // request to a path the mux does not serve produces the same redirect (
  // `fetchSession` swallows every failure), so the redirect alone proves
  // nothing. The widget below is what needs a live API.
  await expect(page).toHaveURL(/\/ui\/console\/login$/);

  // `POST /api/v1/platform/flows` — the first call whose result is visible on screen.
  // With a wrong base the widget renders "POST … returned 404" here.
  await expect(page.getByLabel("Email")).toBeVisible();
  await page.getByLabel("Email").fill(user.email);
  await page.getByRole("button", { name: "Continue", exact: true }).click();

  await expect(page.getByRole("textbox", { name: "Password" })).toBeVisible();
  await page.getByRole("textbox", { name: "Password" }).fill(user.password);
  // Registered before the terminal click, because the call fires as soon as
  // the console boots on the other side of the navigation.
  const myProjects = page.waitForResponse(
    (response) => new URL(response.url()).pathname === "/api/v1/platform/users/me/projects",
  );
  await page.getByRole("button", { name: "Sign in", exact: true }).click();

  // Terminal step → `POST /sessions/exchange` with the runtime-discovered
  // publishable key → session cookie → full-document navigation
  // back into the console, where the guard's `GET /sessions/me` now answers
  // 200. Four more calls that only resolve if the base is right.
  await page.waitForURL((url) => !url.pathname.endsWith("/login"));
  // `/` is the project's Overview (D35), which acts on a selected project.
  // The seeded user holds no grant, so `GET /users/me/projects` lists
  // nothing and there is no project to select for them
  // (`resolveDefaultProjectScope`): `/` lands on Projects instead, never on the
  // project the console signed into, which they could not manage.
  // That read is authenticated by the session cookie alone (#1237), so it
  // answering 200 is what proves the base and the cookie are right.
  expect((await myProjects).status()).toBe(200);
  await expect(page).toHaveURL(/\/ui\/console\/projects(\?|$)/);
  expect(new URL(page.url()).searchParams.get("project")).toBeNull();

  // The shell, not the screen: it is what shows the signed-in console was
  // reached. Projects is the home, heading the account's list in the sidebar.
  await expect(page.getByRole("button", { name: /^Account:/ })).toBeVisible();
  await expect(page.getByRole("navigation", { name: "Account" })).toBeVisible();
  await expect(page.getByRole("navigation", { name: "Primary" })).toHaveCount(0);
  await expect(page.getByRole("region", { name: "Create your first project" })).toBeVisible();
  expect(violations, "policy violations").toEqual([]);
});

test("manages the project with the session cookie alone", async ({ page, seed, zitadel }) => {
  // #1300: nothing on this lane holds the project secret — the binary serves
  // the console and the API at one origin and no proxy adds a credential — so
  // a granted operator's session cookie is what authorizes a management read
  // and a management write. The grant is written from the test process.
  const operator = await seed.user();
  const colleague = await seed.user();
  await signIn(page, zitadel, operator, EMBEDDED_LOGIN_URL);

  await page.goto("/ui/console/users");
  await expect(page.getByRole("link", { name: colleague.email, exact: true })).toBeVisible();

  const name = uniqueName("Embedded");
  await page.goto("/ui/console/teams?status=active");
  const addTeam = await openAddTeam(page);
  await addTeam.name.fill(name);
  const created = page.waitForResponse(
    (response) =>
      /^\/api\/v1\/(platform|projects\/[^/]+)\/teams$/.test(new URL(response.url()).pathname) &&
      response.request().method() === "POST",
  );
  await addTeam.submit.click();
  expect((await created).status()).toBe(201);
  await expect(page.getByRole("link", { name, exact: true })).toBeVisible();
});

test("shows each user's team on the Users screen with the session cookie", async ({
  page,
  zitadel,
  seed,
}) => {
  // #1300 §4: `expand: ["teams"]` needs team_membership.read, which a session
  // never carries; QueryUsers lets a session through once it may list the
  // project. Proven through the console, not only the API: without it the
  // Users screen falls back to the unexpanded read and drops its Member of column,
  // while every Go test stays green.
  const { projectId, schemaId } = zitadel.handle;
  const team = await withErrorBody(
    zitadel.api.createTeam({ name: uniqueName("Support") }, { project_id: projectId }),
  );
  // Created straight into the team: the membership the Member of column shows.
  const member = seed.identity().email;
  await withErrorBody(
    zitadel.api.createUser(
      { schema: schemaId, attributes: { email: member } },
      { project_id: projectId, team_id: team.id },
    ),
  );
  await signIn(page, zitadel, await seed.user(), EMBEDDED_LOGIN_URL);

  await page.goto("/ui/console/users");
  await expect(page.getByRole("columnheader", { name: "Member of" })).toBeVisible();
  const row = page.getByRole("row").filter({ hasText: member });
  await expect(row.getByText(team.name, { exact: true })).toBeVisible();
});

test("calls the API only under /api/v1", async ({ page, baseURL }) => {
  const server = new URL(baseURL ?? "http://localhost").origin;
  const outside: string[] = [];
  page.on("request", (request) => {
    const url = new URL(request.url());
    if (
      url.origin === server &&
      ["fetch", "xhr"].includes(request.resourceType()) &&
      url.pathname !== "/console/runtime.json" &&
      !url.pathname.startsWith("/api/v1/")
    ) {
      outside.push(`${request.method()} ${url.pathname}`);
    }
  });

  await page.goto("/ui/console/");
  await expect(page.getByLabel("Email")).toBeVisible();

  // Until 1.0.0 the root answers the API's paths too (ADR 077), so a call
  // there would work and only this notices it. Asserted on the request side
  // so the failure names what was called.
  expect(outside).toEqual([]);
});

test("serves the runtime document the console bootstraps from", async ({ page, zitadel }) => {
  const response = await page.request.get("/console/runtime.json");
  expect(response.status()).toBe(200);

  // Mounted at a root path, independent of where the SPA lives, and naming
  // the deployment's own project — the one the widget above signed into.
  await expect(response.json()).resolves.toMatchObject({
    mode: "standalone",
    console_project_id: zitadel.handle.projectId,
  });
});
