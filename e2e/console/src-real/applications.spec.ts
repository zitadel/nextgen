import { expect, test } from "@zitadel/testing/playwright";

import { registerApplication } from "../support/api";
import { expectNoErrorBoundary } from "../support/screens";
import { signIn } from "../support/sign-in";

/**
 * Applications against a real instance: the list reads `POST
 * /applications/query` with the session cookie, and its row and the detail
 * read the `declared` the server stores, not a fixture of it.
 */
test("lists a registered application and opens it", async ({ page, zitadel, seed }) => {
  await signIn(page, zitadel, await seed.user());
  const slug = `e2e-shop-${Date.now()}`;
  const id = await registerApplication(zitadel, slug);

  await page.goto("/");
  await page
    .getByRole("navigation", { name: "Primary" })
    .getByRole("link", { name: "Applications" })
    .click();

  const row = page.getByRole("row").filter({ has: page.getByRole("link", { name: slug }) });
  await expect(row.getByText("Registered")).toBeVisible();
  await row.getByRole("link", { name: slug }).click();

  await expect(page).toHaveURL(new RegExp(`/applications/${id}`));
  const overview = page.locator("[data-slot=card]").filter({
    has: page.getByRole("heading", { level: 2, name: "Overview" }),
  });
  await expect(overview.getByText("Registered")).toBeVisible();
  await expectNoErrorBoundary(page);
});
