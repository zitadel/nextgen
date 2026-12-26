import type { Page } from "@playwright/test";
import { expect, loginWithPassword, type SeededUser, test } from "@zitadel/testing/playwright";

/** What a fixture declares about its framework; everything else is shared. */
export interface ConformanceOptions {
  /**
   * A route the framework's server SDK guards, which the SDK's skill writes
   * for it: a signed-out visit must land on `/login`. Omit it for a
   * single-page app, which has no server to guard a route.
   */
  protectedRoute?: string;
}

const loginUrl = /\/login(?:[/?#]|$)/;
const profileUrl = /\/profile(?:[/?#]|$)/;

/**
 * Registers the conformance test in the fixture's spec file: what every app
 * wired the way its SDK's skill says must do against a fresh project on a real server.
 * The pages are the scaffold's own: `/login` renders `<ZitadelLogin>`, which
 * sends a signed-in user to `/profile`, and `/profile` renders
 * `<ZitadelSession>`, whose Sign out returns to `/login`.
 */
export function conformanceSuite(options: ConformanceOptions = {}): void {
  test("a seeded user signs in, holds the app's session cookie, signs out and signs in again", async ({
    page,
    seed,
  }) => {
    const { protectedRoute } = options;
    if (protectedRoute) {
      // Whether a router ignores the case of a path is its own choice.
      await test.step(`${protectedRoute} in capitals lands on /login or nowhere`, async () => {
        const response = await page.goto(protectedRoute.toUpperCase());
        expect(loginUrl.test(page.url()) || response?.status() === 404).toBe(true);
      });
      await test.step(`a signed-out visit to ${protectedRoute} lands on /login`, async () => {
        await page.goto(protectedRoute);
        await expect(page).toHaveURL(loginUrl);
      });
    }

    const user = await seed.user();
    await test.step("sign in", async () => {
      await signIn(page, user);
      await expectSessionCookie(page);
    });

    await test.step("sign out", async () => {
      await page.getByRole("button", { name: /sign out/i }).click();
      await expect(page).toHaveURL(loginUrl);
      await expect
        .poll(async () => (await sessionCookie(page)) !== undefined, { timeout: 10_000 })
        .toBe(false);
    });

    await test.step("sign in again", async () => {
      await signIn(page, user);
      await expectSessionCookie(page);
    });
  });
}

async function signIn(page: Page, user: SeededUser): Promise<void> {
  if (!loginUrl.test(page.url())) {
    await page.goto("/login");
  }
  await loginWithPassword(page, user);
  await expect(page).toHaveURL(profileUrl, { timeout: 30_000 });
  // <ZitadelSession> reads "Signed in as <identity>"; the default schema's
  // identity is the email.
  await expect(page.getByText(user.email)).toBeVisible({ timeout: 30_000 });
  await expect(page.getByRole("button", { name: /sign out/i })).toBeVisible();
}

/**
 * The server's session cookie, under the name it has for the app's URL, with
 * or without the project id the SDK appends (ADR 073): `zitadel_session` or
 * `__Host-zitadel_session`, each optionally followed by `_<projectId>`.
 * Which one a framework's proxy holds is not this suite's concern; a session
 * cookie under either form is the claim.
 */
const SESSION_COOKIE = /^(__Host-)?zitadel_session(_|$)/;

async function sessionCookie(page: Page) {
  return (await page.context().cookies()).find((cookie) => {
    return SESSION_COOKIE.test(cookie.name) && cookie.value !== "";
  });
}

async function expectSessionCookie(page: Page): Promise<void> {
  await expect
    .poll(async () => (await sessionCookie(page)) !== undefined, { timeout: 10_000 })
    .toBe(true);
  expect((await sessionCookie(page))?.httpOnly).toBe(true);
}
