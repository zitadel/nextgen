import { expect, test } from "@zitadel/testing/playwright";

import { applyConfiguration } from "../support/api";
import { expectNoErrorBoundary } from "../support/screens";
import { signIn } from "../support/sign-in";

/**
 * What a project serves, against a real instance.
 *
 * What this covers that the unit specs cannot is the round trip: the revision
 * and origins the server answers for its live configuration, and the OAuth
 * settings revision behind the configuration's `oauth` resource, are what
 * Overview and the origins' issuers show. A fixture can only assert the shape
 * the spec author believed in; this asserts the shape the server actually
 * writes.
 *
 * One at a time: the tests share the instance's project, and each apply
 * replaces what it serves.
 */
test.describe.configure({ mode: "serial" });

test("shows the applied configuration on Overview", async ({ page, zitadel, seed }) => {
  await signIn(page, zitadel, await seed.user());
  const message = `e2e apply ${Date.now()}`;
  const origin = `https://${Date.now()}.e2e.acme.test`;
  const { revision } = await applyConfiguration(zitadel, { message, origin });

  await page.goto(`/?project=${zitadel.handle.projectId}`);
  const production = page.getByRole("region", { name: "Production" });
  // The revision as `zitadel deploy` prints it: the digest's first 12 digits.
  await expect(
    production.getByText(revision.slice("sha256:".length, "sha256:".length + 12)),
  ).toBeVisible();
  await expect(production.getByText(message)).toBeVisible();
  await expect(production.getByRole("link", { name: origin })).toBeVisible();
  await expectNoErrorBoundary(page);
});

test("reads the applied OAuth switch and gives its origin an issuer URL", async ({
  page,
  zitadel,
  seed,
}) => {
  await signIn(page, zitadel, await seed.user());
  // What the unit specs stub: the `oauth` resource the server serves, the
  // settings revision behind it, and the origins the apply reached.
  const origin = `https://${Date.now()}.e2e.acme.test`;
  await applyConfiguration(zitadel, { message: `e2e oauth ${Date.now()}`, origin, oauth: true });
  const projectId = zitadel.handle.projectId;

  await page.goto(`/project/general?project=${projectId}`);
  const origins = page.getByRole("region", { name: "Origins" });
  await expect(origins.getByText("OAuth authorization server").locator("..")).toContainText(
    "Enabled",
  );
  const row = origins.getByRole("listitem").filter({ hasText: origin });
  await expect(row).toContainText(`${origin}/__nextgen/oauth/${projectId}`);
  await expect(row.getByRole("link", { name: `OAuth metadata for ${origin}` })).toHaveAttribute(
    "href",
    `${origin}/.well-known/oauth-authorization-server/__nextgen/oauth/${projectId}`,
  );
  await expectNoErrorBoundary(page);
});
