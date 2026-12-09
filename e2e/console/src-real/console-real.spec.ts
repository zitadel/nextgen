import { expect, test } from "@zitadel/testing/playwright";

import { expectNoErrorBoundary } from "../support/screens";
import { signIn } from "../support/sign-in";

/**
 * The console's home against a real instance. The console keeps only the
 * screens a person needs in a browser (sign-in, consent, claim, invitations,
 * their account); projects are run by an agent over MCP, so the home says
 * where the MCP endpoint is and lists the person's projects.
 */

test("lands on the home, which names the MCP endpoint and the person's projects", async ({
  page,
  zitadel,
  seed,
}) => {
  // The dev server includes the router devtools, which unit tests and the
  // production build omit. Catch incompatible router/devtools dependencies.
  const pageErrors: string[] = [];
  page.on("pageerror", (error) => pageErrors.push(error.message));

  // The list is the projects this person can act on (`GET /users/me/projects`),
  // so the operator needs a grant on the project before it shows up.
  await signIn(page, zitadel, await seed.user());

  await expect(page.getByRole("heading", { name: "Run Zitadel from your agent" })).toBeVisible();
  await expect(page.getByText(/\/api\/v1\/mcp$/).first()).toBeVisible();
  await expect(page.getByText(zitadel.handle.projectId, { exact: true })).toBeVisible();
  await expectNoErrorBoundary(page);
  expect(pageErrors).toEqual([]);
});

test("keeps the project credential out of browser requests and resources", async ({
  page,
  zitadel,
  seed,
}) => {
  // Sign in first (Console ADR 0003): the home sits behind the auth guard, and
  // the login exchange itself must not leak the project secret either — the
  // listener below starts before any navigation under test.
  await signIn(page, zitadel, await seed.user());

  const inspectedResponses: Array<Promise<string | undefined>> = [];
  page.on("response", (response) => {
    const contentType = response.headers()["content-type"] ?? "";
    const textual =
      contentType.includes("html") ||
      contentType.includes("css") ||
      contentType.includes("javascript") ||
      contentType.includes("json");
    if (!textual) return;

    inspectedResponses.push(
      response
        .text()
        .then((body) => (body.includes(zitadel.handle.projectSecret) ? response.url() : undefined))
        .catch(() => undefined),
    );
  });

  // The home's own read. It is session-authenticated, so the browser request
  // carries no bearer — and the proxy adding one on the way through must not
  // show up here either.
  const responsePromise = page.waitForResponse(
    (response) => new URL(response.url()).pathname === "/api/v1/users/me/projects",
  );

  await page.goto("/");
  const response = await responsePromise;

  expect(response.request().headers().authorization).toBeUndefined();
  expect(response.ok()).toBe(true);
  await expect(page.getByRole("heading", { name: "Run Zitadel from your agent" })).toBeVisible();

  const leakedResources = (await Promise.all(inspectedResponses)).filter(
    (url): url is string => url !== undefined,
  );
  expect(leakedResources).toEqual([]);
  expect((await page.content()).includes(zitadel.handle.projectSecret)).toBe(false);
});
