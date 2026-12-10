import { expect, test } from "@zitadel/testing/playwright";

import { recordPolicyViolations } from "../support/policy";
import { EMBEDDED_LOGIN_URL, signIn } from "../support/sign-in";

/**
 * The console as the Go binary serves it (Console ADR 0002 §4).
 *
 * Everything here is ordinary console behaviour that the other two suites
 * already appear to cover. The difference is the server: this one is the
 * built binary, serving the SPA out of `internal/staticui/console` and the
 * ogen API under `/api/v1`, with no proxy in between. That makes the
 * console's API base a real claim about a real routing table instead of a
 * string nobody checks — the claim that once shipped wrong, as `/api/*`
 * against a mux that served the API at the root.
 *
 * Keep the assertions here about *reaching the API*. Console features belong
 * in `src-real/`, which runs the same screens through the Vite dev proxy.
 */

test("serves the console's favicons from the binary", async ({ request }) => {
  const response = await request.get("/ui/console/favicons/dark/favicon-32x32.png");
  expect(response.ok()).toBe(true);
  // The handler's SPA fallback answers an unknown path with index.html and a 200.
  expect(response.headers()["content-type"]).toBe("image/png");
});

test("signs in end to end against the embedded API", async ({ page, seed }) => {
  const user = await seed.user();
  // The binary sends the console's policies with every page of it; the
  // sign-in and the shell break neither.
  const violations = await recordPolicyViolations(page);

  await page.goto("/ui/console/");

  // The guard's `GET /sessions/me` has to reach the API to answer 401; a
  // request to a path the mux does not serve produces the same redirect (
  // `fetchSession` swallows every failure), so the redirect alone proves
  // nothing. The widget below is what needs a live API.
  await expect(page).toHaveURL(/\/ui\/console\/login$/);

  // `POST /api/v1/flows` — the first call whose result is visible on screen.
  // With a wrong base the widget renders "POST … returned 404" here.
  await expect(page.getByLabel("Email")).toBeVisible();
  await page.getByLabel("Email").fill(user.email);
  await page.getByRole("button", { name: "Continue", exact: true }).click();

  await expect(page.getByRole("textbox", { name: "Password" })).toBeVisible();
  await page.getByRole("textbox", { name: "Password" }).fill(user.password);
  // Registered before the terminal click, because the call fires as soon as
  // the console boots on the other side of the navigation.
  const myProjects = page.waitForResponse(
    (response) => new URL(response.url()).pathname === "/api/v1/users/me/projects",
  );
  await page.getByRole("button", { name: "Sign in", exact: true }).click();

  // Terminal step → `POST /sessions/exchange` with the runtime-discovered
  // publishable key → session cookie → full-document navigation
  // back into the console, where the guard's `GET /sessions/me` now answers
  // 200. Four more calls that only resolve if the base is right.
  await page.waitForURL((url) => !url.pathname.endsWith("/login"));
  // `/` is the home, which lists the person's projects. That read is
  // authenticated by the session cookie alone (#1237), so it answering 200 is
  // what proves the base and the cookie are right.
  expect((await myProjects).status()).toBe(200);
  await expect(page).toHaveURL(/\/ui\/console\/(\?|$)/);

  // The shell, not the screen: it is what shows the signed-in console was
  // reached.
  await expect(page.getByRole("button", { name: "Sign out", exact: true })).toBeVisible();
  await expect(page.getByRole("link", { name: "Account", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Run Zitadel from your agent" })).toBeVisible();
  expect(violations, "policy violations").toEqual([]);
});

test("disconnects the person's apps with the session cookie alone", async ({
  page,
  seed,
  zitadel,
}) => {
  // #1300: nothing on this lane holds the project secret — the binary serves
  // the console and the API at one origin and no proxy adds a credential — so
  // the session cookie, with its CSRF token, is what authorizes the write.
  await signIn(page, zitadel, await seed.user(), EMBEDDED_LOGIN_URL);

  await page.goto("/ui/console/account");
  await page.getByRole("button", { name: "Disconnect all", exact: true }).click();
  const confirm = page.getByRole("alertdialog", { name: "Disconnect all apps?" });
  const revoked = page.waitForResponse(
    (response) =>
      new URL(response.url()).pathname === "/api/v1/users/me/consents" &&
      response.request().method() === "DELETE",
  );
  await confirm.getByRole("button", { name: "Disconnect all", exact: true }).click();
  expect((await revoked).status()).toBe(204);
});

test("calls the API only under /api/v1", async ({ page, baseURL }) => {
  const server = new URL(baseURL ?? "http://localhost").origin;
  const outside: string[] = [];
  page.on("request", (request) => {
    const url = new URL(request.url());
    if (
      url.origin === server &&
      ["fetch", "xhr"].includes(request.resourceType()) &&
      url.pathname !== "/console/runtime.json" &&
      !url.pathname.startsWith("/api/v1/")
    ) {
      outside.push(`${request.method()} ${url.pathname}`);
    }
  });

  await page.goto("/ui/console/");
  await expect(page.getByLabel("Email")).toBeVisible();

  // Until 1.0.0 the root answers the API's paths too (ADR 077), so a call
  // there would work and only this notices it. Asserted on the request side
  // so the failure names what was called.
  expect(outside).toEqual([]);
});

test("serves the runtime document the console bootstraps from", async ({ page, zitadel }) => {
  const response = await page.request.get("/console/runtime.json");
  expect(response.status()).toBe(200);

  // Mounted at a root path, independent of where the SPA lives, and naming
  // the deployment's own project — the one the widget above signed into.
  await expect(response.json()).resolves.toMatchObject({
    mode: "standalone",
    console_project_id: zitadel.handle.projectId,
  });
});
