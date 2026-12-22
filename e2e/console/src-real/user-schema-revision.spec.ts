import { randomUUID } from "node:crypto";

import { expect, test } from "@zitadel/testing/playwright";

import { createSchemaFromSeed, withErrorBody } from "../support/api";
import { expectNoErrorBoundary } from "../support/screens";
import { signIn } from "../support/sign-in";

/**
 * The user detail screen's schema revision link against a real instance.
 *
 * The unit specs cover what the link renders and where it points, and the
 * router's encoding of the id is client-only. What only a live backend proves
 * is that the dev proxy and the API route accept a `$id` URL id, `%2F` and
 * all, and return that schema, and that the schema page's history read, keyed
 * by the document's own `objectType`, finds the schema itself as its latest
 * revision on a real server. The seeded schema has a plain `sch_*` id, so the
 * test writes its own schema with a `$id` and puts the subject on it.
 */

test("opens a user's URI schema revision from the user detail screen", async ({
  page,
  zitadel,
  seed,
}) => {
  const { projectId } = zitadel.handle;
  const suffix = randomUUID();
  const title = `Revision ${suffix}`;
  const uri = `https://e2e.test/schemas/${suffix}.json`;
  const schema = await createSchemaFromSeed(zitadel, { $id: uri, title });
  expect(schema.revision_id).toBe(uri);
  const email = seed.identity().email;
  const user = await withErrorBody(
    zitadel.api.createUser(projectId, { schema: schema.revision_id, attributes: { email } }),
  );

  const actor = await seed.user();
  await signIn(page, zitadel, actor);
  // Straight to the user: this spec is about the detail screen, and the
  // list's first page on a busy instance need not hold this user.
  await page.goto(`/users/${user.id}`);
  await expect(page.getByRole("heading", { name: email })).toBeVisible();

  // Two links name the schema: its title opens the newest revision, the box
  // the revision this user is on. With one revision both open it; the box
  // carries the id in its name.
  const panel = page.getByRole("tabpanel");
  expect(
    await panel.getByRole("link", { name: title, exact: true }).getAttribute("href"),
  ).toContain(`/schemas/revisions/${encodeURIComponent(schema.revision_id)}`);
  await panel.getByRole("link", { name: schema.revision_id }).click();

  await expect(page).toHaveURL((url) =>
    url.pathname.endsWith(`/schemas/revisions/${encodeURIComponent(schema.revision_id)}`),
  );
  await expect(page.getByRole("heading", { name: title })).toBeVisible();
  // The revision picker lists the schema's own history, this one revision,
  // and marks it Latest; a URI id survives the round trip into the picker too,
  // shortened on the trigger and whole in the id's title.
  const picker = page.getByRole("combobox", { name: "Schema revision" });
  await expect(picker.getByTitle(schema.revision_id)).toBeVisible();
  await expect(picker).toContainText("Latest");
  await expectNoErrorBoundary(page);
});
