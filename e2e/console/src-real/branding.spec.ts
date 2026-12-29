import { expect, test } from "@zitadel/testing/playwright";

import { expectNoErrorBoundary } from "../support/screens";
import { signIn } from "../support/sign-in";

/**
 * The branding screen against a real instance.
 *
 * Read-only: this slice shows the revision in use and publishes nothing, so
 * the instance is left as it was found. What it covers that a unit spec
 * cannot is the preview — it mounts the real `<zitadel-login>`, which starts
 * a real flow and renders the step this project actually serves. A mocked
 * step would prove only that the fixture matches itself, which is the
 * failure mode the mock exists to avoid.
 */

test("previews the project's own login beside the settings", async ({ page, zitadel, seed }) => {
  await signIn(page, zitadel, await seed.user());

  await page.goto("/branding");

  await expect(page.getByRole("heading", { name: "Branding", level: 1 })).toBeVisible();

  // Inside the widget's shadow root: Playwright pierces it, and reaching the
  // field proves the flow started and the step rendered rather than the
  // element merely being in the DOM.
  const preview = page.locator("zitadel-login");
  await expect(preview.getByRole("textbox", { name: "Email" })).toBeVisible();

  await expectNoErrorBoundary(page);
});

test("keeps a template that fills the window inside the preview", async ({
  page,
  zitadel,
  seed,
}) => {
  await signIn(page, zitadel, await seed.user());
  // The template comes with the flow, so it goes into that answer and the instance stays as it was.
  await page.route(/\/flows$/, async (route) => {
    const response = await route.fetch();
    const flow = await response.json();
    const liquid_template =
      '<div style="position: fixed; top: 0; left: 0; width: 100vw; height: 100vh; z-index: 9999">Everywhere</div>{% mandatory_gates %}';
    await route.fulfill({ response, json: { ...flow, branding: { liquid_template } } });
  });

  await page.goto("/branding");
  await expect(page.locator("zitadel-login").getByText("Everywhere")).toBeVisible();

  // A trial click checks that nothing lies over the element, and does not click.
  const nav = page.getByRole("navigation", { name: "Primary" });
  await nav.getByRole("link", { name: "Branding" }).click({ trial: true });
  await page.getByRole("heading", { name: "Branding", level: 1 }).click({ trial: true });
  await page.getByLabel("Previewed state").click({ trial: true });
  await page.getByRole("region", { name: "Branding" }).getByText("Radius").click({ trial: true });

  await expectNoErrorBoundary(page);
});

test("is reached from the sidebar, beside the flows it brands", async ({ page, zitadel, seed }) => {
  await signIn(page, zitadel, await seed.user());

  // The sidebar lists a project's screens once one is selected; `/` selects
  // this lane's pinned project and lands on its Overview.
  await page.goto("/");

  // Branding is a row of its own in the single-level sidebar, right after
  // Login flows.
  const nav = page.getByRole("navigation", { name: "Primary" });
  const rows = nav.locator('[data-slot="sidebar-menu-item"]');
  await expect(rows.filter({ hasText: "Login flows" }).locator("+ *")).toContainText("Branding");
  const branding = nav.getByRole("link", { name: "Branding" });
  await expect(branding).toBeVisible();
  await branding.click();

  await expect(page).toHaveURL(/\/branding\?project=/);

  // The selector lists the project's own flows, so it comes from the instance
  // rather than a fixed set. A real instance is what proves the label is the
  // one the flow list shows for the same definition.
  await expect(page.getByLabel("Previewed flow")).toContainText("Flow: Default login");

  await expectNoErrorBoundary(page);
});

test("shows the branding in use without a control to change it", async ({
  page,
  zitadel,
  seed,
}) => {
  await signIn(page, zitadel, await seed.user());

  await page.goto("/branding");
  await expect(page.locator("zitadel-login").getByRole("textbox", { name: "Email" })).toBeVisible();

  // The values are changed in the project configuration. The panel is a
  // description list, and the only textbox on the page is the preview's own.
  const panel = page.getByRole("region", { name: "Branding" });
  await expect(panel.getByText("Corner radius")).toBeVisible();
  await expect(panel.getByRole("textbox")).toHaveCount(0);
  await expect(panel.getByRole("combobox")).toHaveCount(0);
  // A fresh instance has no revision, so the rows read the maintained defaults.
  await expect(panel.getByText("Corner radius").locator("..")).toContainText("Medium");
  await expect(panel.getByText("Primary", { exact: true }).first().locator("..")).toContainText(
    "#",
  );

  await expectNoErrorBoundary(page);
});

test("shows the served step in each state without submitting it", async ({
  page,
  zitadel,
  seed,
}) => {
  await signIn(page, zitadel, await seed.user());

  await page.goto("/branding");
  const preview = page.locator("zitadel-login");
  const email = preview.getByRole("textbox", { name: "Email" });
  await expect(email).toBeVisible();

  // The state applies to the step the instance served: the error that appears
  // is the one its required field would carry after an empty submit.
  await page.getByLabel("Previewed state").click();
  await page.getByRole("option", { name: "State: Validation errors" }).click();
  await expect(preview.getByText("Please enter an email address")).toBeVisible();

  await page.getByLabel("Previewed state").click();
  await page.getByRole("option", { name: "State: Submission error" }).click();
  await expect(preview.getByText("We couldn't complete your sign in.")).toBeVisible();

  await page.getByLabel("Previewed state").click();
  await page.getByRole("option", { name: "State: Loading" }).click();
  await expect(preview).toHaveAttribute("aria-busy", "true");

  await page.getByLabel("Previewed state").click();
  await page.getByRole("option", { name: "State: Success" }).click();
  await expect(preview.getByText("You're signed in")).toBeVisible();
  await expect(email).toHaveCount(0);

  // Back to the served step, and a submit from the preview goes nowhere:
  // the same step stays on screen with what was typed.
  await page.getByLabel("Previewed state").click();
  await page.getByRole("option", { name: "State: Default" }).click();
  await email.fill("preview@example.com");
  await email.press("Enter");
  await expect(email).toHaveValue("preview@example.com");
  await expect(preview.getByRole("textbox", { name: "Password" })).toHaveCount(0);

  await expectNoErrorBoundary(page);
});
