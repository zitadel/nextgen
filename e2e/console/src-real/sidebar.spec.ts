import { expect, test } from "@zitadel/testing/playwright";

import { signIn } from "../support/sign-in";

/**
 * The sidebar's widths against a real browser: jsdom lays nothing out, so a
 * unit spec can say which state the sidebar is in but not how wide it draws.
 */
test("is 256px from 1024px and a 48px rail of 32px squares below", async ({
  page,
  zitadel,
  seed,
}) => {
  await page.setViewportSize({ width: 1024, height: 900 });
  await signIn(page, zitadel, await seed.user());
  await page.goto("/");

  const nav = page.getByRole("navigation", { name: "Primary" });
  const main = page.getByRole("main");
  await expect(nav.getByRole("link", { name: "Overview" })).toBeVisible();
  await expect.poll(async () => (await main.boundingBox())?.x).toBe(256);

  // Narrower, with no choice made, it follows the window.
  await page.setViewportSize({ width: 1023, height: 900 });
  await expect.poll(async () => (await main.boundingBox())?.x).toBe(48);
  const overview = await nav.getByRole("link", { name: "Overview" }).boundingBox();
  expect(overview).toMatchObject({ x: 8, width: 32, height: 32 });
});

test("keeps the 48px rail on a phone, where the toggle opens the list as a sheet", async ({
  page,
  zitadel,
  seed,
}) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await signIn(page, zitadel, await seed.user());
  await page.goto("/");

  const main = page.getByRole("main");
  await expect.poll(async () => (await main.boundingBox())?.x).toBe(48);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390);

  await page.getByRole("button", { name: "Toggle Sidebar" }).first().click();
  const sheet = page.getByRole("dialog", { name: "Sidebar" });
  await expect(sheet.getByRole("link", { name: "Overview" })).toBeVisible();
  // The rail behind it has not moved the page.
  expect((await main.boundingBox())?.x).toBe(48);
});
