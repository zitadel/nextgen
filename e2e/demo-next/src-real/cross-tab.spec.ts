import { expect, test } from "@zitadel/testing/playwright";

test("signing out in one tab removes the user menu of another tab without a reload", async ({
  authenticatedPage,
}) => {
  const { page } = authenticatedPage;
  const menu = (target: typeof page) => target.getByRole("button", { name: /user menu/i });
  await page.goto("/admin");
  await expect(menu(page)).toBeVisible();

  const other = await page.context().newPage();
  await other.goto("/admin");
  await expect(menu(other)).toBeVisible();

  await menu(page).click();
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page).toHaveURL(/\/login/);

  await expect(menu(other)).toBeHidden();
});
