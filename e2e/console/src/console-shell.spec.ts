/**
 * Console shell smoke test.
 *
 * The console used to host an atom playground (mirrored against the Lit dev
 * server) and this project asserted Lit <-> React parity. That parity gate now
 * lives in Storybook (`@storybook/addon-vitest`, which runs in CI). The console
 * is the real settings app behind an auth guard (Console ADR 0003), so this
 * spec proves the built SPA mounts under its embed base (`/ui/console/`,
 * exercising the `vite preview` base config in `apps/console/vite.config.ts`)
 * and that boot behaves against a backend-less preview.
 *
 * `vite preview` proxies nothing, so every test here stubs
 * `/console/runtime.json` itself — which is the point of the lane after
 * Console ADR 0004 §3: the console tells a server it cannot reach apart from
 * a deployment that has no project yet, and only the second one is the "run
 * `project create`" hint. Leaving the endpoint unstubbed would exercise the
 * connectivity error, not the guard. (The build under test carries no
 * `VITE_CONSOLE_RUNTIME_FALLBACK`, deliberately: that opt-in is for humans
 * running a backend-less preview, and a lane that set it could no longer see
 * the error state at all.)
 */
import { expect, test } from "@playwright/test";

import { AWAITING_SETUP, breakRuntime, dropRuntime, serveRuntime } from "../support/runtime";

test("serves its own favicons under the embed base", async ({ page, request }) => {
  await serveRuntime(page, AWAITING_SETUP);
  await page.goto("/ui/console/");
  const hrefs = await page
    .locator('link[rel~="icon"], link[rel="apple-touch-icon"]')
    .evaluateAll((links) => links.map((link) => (link as HTMLLinkElement).href));
  expect(hrefs.length).toBeGreaterThan(0);
  for (const href of hrefs) {
    expect(new URL(href).pathname).toMatch(/^\/ui\/console\/favicons\//);
    const response = await request.get(href);
    expect(response.ok(), href).toBe(true);
    // The SPA fallback answers an unknown path with index.html and a 200.
    expect(response.headers()["content-type"], href).toMatch(/^image\//);
  }
});

test("unauthenticated console redirects to login under the embed base", async ({ page }) => {
  // The console build is served under `/ui/console/` (it embeds in the Go
  // server), so the app only mounts there — not at the origin root. With no
  // session backend, the `_authed` guard must land on the login route, where
  // the project-less runtime document renders the `project create` hint.
  await serveRuntime(page, AWAITING_SETUP);
  await page.goto("/ui/console/");
  await expect(page.getByRole("heading", { name: "No project yet" })).toBeVisible();

  const url = new URL(page.url());
  expect(url.pathname).toBe("/ui/console/login");
  // Root requests carry no ?next= (kept clean by the guard).
  expect(url.searchParams.get("next")).toBeNull();
});

test("deep links survive the auth guard via ?next=", async ({ page }) => {
  await serveRuntime(page, AWAITING_SETUP);
  await page.goto("/ui/console/users");
  await expect(page.getByRole("heading", { name: "No project yet" })).toBeVisible();

  const url = new URL(page.url());
  expect(url.pathname).toBe("/ui/console/login");
  expect(url.searchParams.get("next")).toBe("/users");
});

test("an erroring runtime endpoint renders a retryable connectivity error", async ({ page }) => {
  // The failure this replaces: a 500 used to render "No project yet", sending
  // an operator to `project create` for a server outage (Console ADR 0004 §3).
  const recover = await breakRuntime(
    page,
    { status: 500, contentType: "application/json", body: `{"error":"boom"}` },
    AWAITING_SETUP,
  );

  await page.goto("/ui/console/");
  await expect(page.getByRole("heading", { name: "Server unavailable" })).toBeVisible();
  await expect(page.getByText("the server answered 500")).toBeVisible();
  await expect(page.getByRole("heading", { name: "No project yet" })).toBeHidden();
  // The router never mounted, so no guard redirect happened either.
  expect(new URL(page.url()).pathname).toBe("/ui/console/");

  // Retry is a real second attempt, not a reload hint: recovering the server
  // hands the operator the console on one click.
  recover();
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(page.getByRole("heading", { name: "No project yet" })).toBeVisible();
  expect(new URL(page.url()).pathname).toBe("/ui/console/login");
});

test("an unreachable runtime endpoint renders the same connectivity error", async ({ page }) => {
  await dropRuntime(page);

  await page.goto("/ui/console/");
  await expect(page.getByRole("heading", { name: "Server unavailable" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "No project yet" })).toBeHidden();
});
