import { expect, test } from "@zitadel/testing/playwright";

import { expectNoErrorBoundary } from "../support/screens";
import { signIn } from "../support/sign-in";

/**
 * Account (`/account`), against a real instance.
 *
 * The unit spec stubs `GET /users/me`. This proves the signed-in person's own
 * record reaches the screen through the session cookie alone: the identifier
 * shown is the email the seeded user signed in with, and nothing is editable.
 */

test("shows the signed-in person's email, read-only", async ({ page, zitadel, seed }) => {
  const user = await seed.user();
  await signIn(page, zitadel, user);

  await page.goto("/account");

  await expect(page.getByRole("heading", { name: "Account", exact: true })).toBeVisible();
  await expect(page.getByRole("main").getByText(user.email, { exact: true })).toBeVisible();
  await expect(page.getByRole("textbox")).toHaveCount(0);

  // The shell's header names the screens a person still has, Account among
  // them, and no project's.
  await expect(page.getByRole("link", { name: "Account", exact: true })).toBeVisible();
  await expect(page.getByRole("link", { name: "Projects" })).toHaveCount(0);
  await expectNoErrorBoundary(page);
});
