import type { Locator, Page } from "@playwright/test";
import { expect, test } from "@zitadel/testing/playwright";

import { signIn } from "../support/sign-in";

/**
 * The page layout's three widths, in a real browser: jsdom lays nothing out,
 * so a unit spec could only repeat the class names.
 */

const SIDEBAR = 256;
const GUTTER = 24;

async function box(locator: Locator) {
  const bounds = await locator.boundingBox();
  if (!bounds) throw new Error("not laid out");
  return bounds;
}

/** The card a list's table sits in. */
function tableCard(page: Page) {
  return page.getByRole("main").locator("[data-slot=table-container]").locator("xpath=..");
}

test("centres a list at 1120px, a settings form at 704px, and gives Users the whole main area", async ({
  page,
  zitadel,
  seed,
}) => {
  const user = await seed.user();
  await signIn(page, zitadel, user);
  await page.setViewportSize({ width: 1920, height: 900 });
  const main = 1920 - SIDEBAR;

  await page.goto("/teams");
  const title = await box(page.getByRole("heading", { name: "Teams", exact: true }));
  const list = await box(tableCard(page));
  expect(list.width).toBe(1120);
  expect(list.x).toBe(SIDEBAR + (main - 1120) / 2);
  // The title starts where the table does.
  expect(title.x).toBe(list.x);

  await page.goto("/users");
  await expect(page.getByRole("link", { name: user.email, exact: true })).toBeVisible();
  const users = await box(tableCard(page));
  expect(users.x).toBe(SIDEBAR + GUTTER);
  expect(users.width).toBe(main - 2 * GUTTER);
  // The User column takes the room the others leave; the ID column keeps 200px.
  const columns = page.getByRole("columnheader");
  expect((await box(columns.filter({ hasText: /^ID$/ }))).width).toBe(200);
  expect((await box(columns.filter({ hasText: /^User$/ }))).width).toBeGreaterThan(400);

  await page.goto("/account");
  await expect(page.getByLabel("Email", { exact: true })).toBeVisible();
  const form = await box(page.getByRole("main").locator("[data-slot=card]").first());
  expect(form.width).toBe(704);
  expect(form.x).toBe(SIDEBAR + (main - 704) / 2);
});

test("keeps a 24px gutter at 1024px and 16px on a phone, with nothing wider than the window", async ({
  page,
  zitadel,
  seed,
}) => {
  const user = await seed.user();
  await signIn(page, zitadel, user);

  for (const [width, gutter] of [
    [1024, 24],
    [390, 16],
  ] as const) {
    await page.setViewportSize({ width, height: 900 });
    await page.goto("/teams");
    const title = await box(page.getByRole("heading", { name: "Teams", exact: true }));
    const content = await box(page.getByRole("main"));
    expect(title.x - content.x).toBe(gutter);
    // A table too wide for its card scrolls inside it, never the page.
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(width);
  }
});
