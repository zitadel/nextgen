import { apiBaseUrl } from "@zitadel/api/runtime/base-url";
import { expect, SESSION_COOKIE_NAME, test } from "@zitadel/testing/playwright";

/**
 * The session-mint promise: tests start past login. The fixture seeds a user,
 * drives the real flow headlessly, and injects the session cookie — if any of
 * that were fake, the middleware would bounce /admin straight to /login.
 */
test("an authenticatedPage starts on a protected route without visiting login", async ({
  authenticatedPage,
  zitadel,
}) => {
  const { page, user, session } = authenticatedPage;

  await page.goto("/admin");
  await expect(page).toHaveURL(/\/admin(?:[/?#]|$)/);
  await expect(page.getByRole("heading", { name: "Admin" })).toBeVisible();
  // The default schema designates email as the identifier and no display
  // properties, so the identity line renders the seeded user's email.
  await expect(page.getByText(`Signed in as ${user.email}`)).toBeVisible();

  // The same minted token drives session APIs headlessly — the value the
  // future vitest surface builds on, proven without a browser in the loop.
  // The project's /sessions/me authenticates via the session cookie (the SDK middleware's
  // own headless pattern), so send the token the way a cookie would carry it.
  const me = await fetch(
    `${apiBaseUrl(zitadel.handle.baseUrl)}/projects/${zitadel.handle.projectId}/sessions/me`,
    {
      headers: { cookie: `${SESSION_COOKIE_NAME}=${session.sessionToken}` },
    },
  );
  expect(me.status).toBe(200);
  expect(((await me.json()) as { user_id?: string }).user_id).toBe(user.id);
});
