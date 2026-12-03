import type { Page } from "@playwright/test";
import {
  clickFlowAction,
  expect,
  fillFlowField,
  flowAction,
  flowField,
  registerWithPassword,
  sessionCookieName,
  test,
} from "@zitadel/testing/playwright";

async function signOut(page: Page): Promise<void> {
  await page.getByRole("button", { name: "Open user menu" }).click();
  await page.getByRole("button", { name: "Sign out" }).click();
  await page.waitForURL("**/login");
}

async function expectNoSession(page: Page, projectId: string): Promise<void> {
  const cookieName = sessionCookieName(projectId, page.url());
  expect((await page.context().cookies()).some((cookie) => cookie.name === cookieName)).toBe(false);
  const protectedPage = await page.request.get("/admin", { maxRedirects: 0 });
  expect(new URL(protectedPage.headers().location ?? "/admin", page.url()).pathname).toBe("/login");
}

test("a passkey cannot be set up for an account before its password is checked", async ({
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
  // The alert's words are the light DOM of the `zl-alert` that holds it.
  const stepError = login.locator("zl-alert").filter({ has: page.getByRole("alert") });
  await fillFlowField(page, "email", who.email);
  await clickFlowAction(page, "submit");
  await expect(flowField(page, "password")).toBeVisible();
  await expect(flowAction(page, "passkey")).toBeVisible();
  await expect(flowAction(page, "enroll_passkey")).toBeVisible();
  await clickFlowAction(page, "enroll_passkey");

  await expect(login.getByRole("heading", { name: "Set up your passkey" })).toBeVisible();
  await clickFlowAction(page, "passkey_register");
  await expect(stepError).toHaveText("Sign in first, then set up your passkey.");
  await expect(login.getByRole("heading", { name: "Set up your passkey" })).toBeVisible();
  expect(await passkey.credentialCount()).toBe(0);
  await expectNoSession(page, zitadel.handle.projectId);

  // With no credential, Chromium's virtual authenticator rejects the prompt at once.
  await page.goto("/login");
  await fillFlowField(page, "email", who.email);
  await clickFlowAction(page, "submit");
  await clickFlowAction(page, "passkey");
  await expect(stepError).toHaveText("The passkey prompt was closed before completing.");
  expect(await passkey.credentialCount()).toBe(0);
  await expectNoSession(page, zitadel.handle.projectId);
});
