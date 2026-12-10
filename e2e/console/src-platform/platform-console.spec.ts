import { expect, registerWithPassword, test } from "@zitadel/testing/playwright";

import { claimProject } from "../support/api";
import { expectNoErrorBoundary } from "../support/screens";

/**
 * A platform operator in the embedded console (#1300): signed up through the
 * console's own login, so homed in the platform project as a real operator
 * is, and admin of the instance's customer project by claiming it. Every
 * request the browser makes runs on the session cookie alone.
 *
 * The console keeps no project screens: projects are run over MCP. What this
 * pins is that the home lists the claimed customer project, never the
 * platform project the operator signed in to.
 */

test("a platform operator finds the project they claimed on the home", async ({
  page,
  zitadel,
  seed,
}) => {
  const operator = seed.identity();

  await page.goto("/ui/console/");
  await registerWithPassword(page, operator);
  await page.waitForURL((url) => !url.pathname.endsWith("/login"));
  await expect(page.getByRole("button", { name: "Sign out", exact: true })).toBeVisible();

  // Admin on the customer project by claiming it: an unclaimed project
  // cannot grant a platform user (ADR 054 §4 amendment). The claim starts with
  // the project's secret from the test process, never the page.
  await claimProject(zitadel, page);

  // The platform project the console signs in to is the root, not a project:
  // the server marks it, and the home never lists it.
  const runtime = (await (await page.request.get("/console/runtime.json")).json()) as {
    console_project_id?: string;
    platform_project_id?: string;
  };
  expect(runtime.platform_project_id).toBeTruthy();
  expect(runtime.platform_project_id).toBe(runtime.console_project_id);

  await page.goto("/ui/console/");
  await expect(page.getByText(zitadel.handle.projectId, { exact: true })).toBeVisible();
  await expect(page.getByText(runtime.platform_project_id ?? "", { exact: true })).toHaveCount(0);
  await expectNoErrorBoundary(page);
});

/**
 * A platform operator reads their own account: the page shows who is signed
 * in and has nothing to edit (profile changes go through the agent).
 */
test("a platform operator sees who is signed in on the account page", async ({ page, seed }) => {
  const operator = seed.identity();

  await page.goto("/ui/console/");
  await registerWithPassword(page, operator);
  await page.waitForURL((url) => !url.pathname.endsWith("/login"));

  await page.getByRole("link", { name: "Account", exact: true }).click();

  await expect(page).toHaveURL(/\/account(\?|$)/);
  await expect(page.getByRole("heading", { name: "Account", exact: true })).toBeVisible();
  await expect(page.getByRole("main").getByText(operator.email, { exact: true })).toBeVisible();
  await expect(page.getByRole("textbox")).toHaveCount(0);
  await expectNoErrorBoundary(page);
});
