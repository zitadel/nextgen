import type { Page } from "@playwright/test";
import {
  clickFlowAction,
  expect,
  fillFlowField,
  loginWithPassword,
  registerWithPassword,
  sessionCookieName,
  test,
} from "@zitadel/testing/playwright";

async function signOut(page: Page): Promise<void> {
  await page.getByRole("button", { name: "Open user menu" }).click();
  await page.getByRole("button", { name: "Sign out" }).click();
  await page.waitForURL("**/login");
}

async function expectSession(page: Page, projectId: string): Promise<void> {
  await page.waitForURL("**/admin", { timeout: 20_000 });
  const cookieName = sessionCookieName(projectId, page.url());
  expect((await page.context().cookies()).some((cookie) => cookie.name === cookieName)).toBe(true);
  expect((await page.request.get("/admin", { maxRedirects: 0 })).status()).toBe(200);
}

test("a passkey set up after the password signs the account in", async ({
  page,
  passkey,
  seed,
  zitadel,
}) => {
  const who = seed.identity();
  await page.goto("/login");
  await registerWithPassword(page, who);
  await page.waitForURL("**/admin", { timeout: 30_000 });
  await signOut(page);

  const login = page.locator("zitadel-login");
  await loginWithPassword(page, who);
  await expect(login.getByRole("heading", { name: "Set up your passkey" })).toBeVisible();
  await clickFlowAction(page, "passkey_register");
  await expectSession(page, zitadel.handle.projectId);
  expect(await passkey.credentialCount()).toBe(1);
  await signOut(page);

  await fillFlowField(page, "email", who.email);
  await clickFlowAction(page, "submit");
  await clickFlowAction(page, "passkey");
  await expectSession(page, zitadel.handle.projectId);
});
