import { expect, test } from "@zitadel/testing/playwright";

import { withErrorBody } from "../support/api";
import { expectNoErrorBoundary, openAddTeam, uniqueName } from "../support/screens";
import { signIn } from "../support/sign-in";

/**
 * End-to-end coverage for the Teams screens against a real instance.
 *
 * The unit specs drive these flows over stubbed responses, which proves the
 * component's behaviour but not the round trip. These cover what only a live
 * backend shows: that a team created through the drawer really reaches
 * `POST /teams` and comes back in the list, that a rename persists through
 * `PATCH /teams/{team_id}`, and that the status column reflects what the server
 * stamped rather than what the console assumed, and that a member added or
 * removed on a team's Users page is one on the server's next read.
 */

test("creates a team through the drawer and lists it", async ({ page, zitadel, seed }) => {
  await signIn(page, zitadel, await seed.user());
  const name = uniqueName("acme");

  await page.goto("/teams");
  await expect(page.getByRole("heading", { name: "Teams", exact: true })).toBeVisible();
  const addTeam = await openAddTeam(page);

  // The submit stays disabled until the one required field has a value.
  await expect(addTeam.submit).toBeDisabled();
  await addTeam.name.fill(name);
  await addTeam.submit.click();

  await expect(addTeam.drawer).toBeHidden();
  await expect(page.getByRole("link", { name, exact: true })).toBeVisible();
  await expectNoErrorBoundary(page);
});

test("opens a team from the list and renames it", async ({ page, zitadel, seed }) => {
  await signIn(page, zitadel, await seed.user());
  const name = uniqueName("rename");
  const renamed = `${name}-renamed`;

  await page.goto("/teams");
  const addTeam = await openAddTeam(page);
  await addTeam.name.fill(name);
  await addTeam.submit.click();

  await page.getByRole("link", { name, exact: true }).click();
  await expect(page.getByRole("heading", { name, exact: true })).toBeVisible();
  // A team lands on its Users; the rename is on Team settings.
  await page
    .getByRole("navigation", { name: "Team" })
    .getByRole("link", { name: "Team settings" })
    .click();

  const field = page.getByLabel("Team name");
  await expect(page.getByRole("button", { name: "Save", exact: true })).toBeDisabled();
  await field.fill(renamed);
  await page.getByRole("button", { name: "Save", exact: true }).click();

  // The save re-runs the loader, so the heading follows the record rather than
  // the field's draft — that is what proves the PATCH landed.
  await expect(page.getByRole("heading", { name: renamed, exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Save", exact: true })).toBeDisabled();
  await expectNoErrorBoundary(page);
});

test("shows the status the API stamped on a team", async ({ page, zitadel, seed }) => {
  await signIn(page, zitadel, await seed.user());
  const name = uniqueName("status");

  await page.goto("/teams");
  const addTeam = await openAddTeam(page);
  await addTeam.name.fill(name);
  await addTeam.submit.click();

  // `team-status` returns `active`, which the list labels `Active`.
  const row = page.getByRole("row").filter({ hasText: name });
  await expect(row.getByText("Active", { exact: true })).toBeVisible();
});

test("adds an existing user to a team, then removes them", async ({ page, zitadel, seed }) => {
  // The picker's search, the membership write and the list's `team_id` filter
  // are three server reads and writes that only agree against a real instance.
  const operator = await seed.user();
  const colleague = await seed.user();
  const team = await withErrorBody(
    zitadel.api.createTeam(zitadel.handle.projectId, { name: uniqueName("members") }),
  );
  await signIn(page, zitadel, operator);
  await page.goto(`/teams/${team.id}/users`);
  const row = page.getByRole("row").filter({ hasText: colleague.email });
  await expect(page.getByRole("tab", { name: "Members" })).toBeVisible();
  await expect(row).toHaveCount(0);

  await page.getByRole("button", { name: "Add user", exact: true }).click();
  await page.getByRole("menuitem", { name: "Add existing user" }).click();
  const dialog = page.getByRole("dialog", { name: "Add existing user" });
  await dialog.getByRole("combobox", { name: "User" }).click();
  await page.getByPlaceholder("Search by email or username").fill(colleague.email);
  await page.getByRole("option").filter({ hasText: colleague.email }).click();
  await dialog.getByRole("button", { name: "Add member", exact: true }).click();

  await expect(dialog).toBeHidden();
  await expect(row).toBeVisible();

  await row.getByRole("button", { name: /^Actions for/ }).click();
  await page.getByRole("menuitem", { name: "Remove" }).click();
  const confirm = page.getByRole("alertdialog", { name: `Remove from ${team.name}?` });
  await expect(confirm.getByText("Their account stays active.")).toBeVisible();
  await confirm.getByRole("button", { name: "Remove", exact: true }).click();

  await expect(row).toHaveCount(0);
  await expectNoErrorBoundary(page);
});
