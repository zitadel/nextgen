import { readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";

import { expect, test, type Page } from "@playwright/test";
import { createZitadelApi, type ZitadelApi, ZitadelClient } from "@zitadel/api/client";
import { identity, loginWithPassword } from "@zitadel/testing/playwright";

import {
  OIDC_MOCK_CLIENT_ID,
  OIDC_MOCK_CLIENT_SECRET,
  OIDC_MOCK_SLUG,
} from "../scripts/oidc-mock.mjs";
import {
  expectSignedIn,
  gotoLogin,
  type JourneyMetadata,
  journeyMetadataOrSkip,
  logout,
  runCli,
  runCliFailing,
} from "./support";

/**
 * Users created on several revisions of one user schema sign in under the
 * same flow (#1672). A flow names its schema by objectType, and a
 * registration lands on the revision the configuration serving the app's
 * origin holds under it (#1673); a user keeps the revision it was created on.
 * So a user created before a schema deploy and one created after it must both
 * sign in, with a password and through the SSO provider, and neither record
 * may change. A save through the API goes live as a deploy does, so the next
 * registration lands on its revision. Deploying the first schema file again
 * (#2115) serves revision 1 again, which moves new registrations back to it
 * and changes no user: everyone still signs in both ways. That deploy saves
 * over the API's change, so it asks first and goes through with `--force`.
 * Its own Playwright project runs it after the other specs, because it leaves
 * the app with SSO enabled, an IdP connection and revision 1 served again.
 */
test.describe.configure({ mode: "serial" });
test.setTimeout(180_000);

const mockUrl = process.env.JOURNEY_OIDC_MOCK_URL ?? "";
// The fixed accounts in tools/oidc-mock/users.json.
const mockPassword = "journey-pass";
const userA = { username: "rev1-user", email: "rev1-user@example.com" };
const userB = { username: "rev2-user", email: "rev2-user@example.com" };
const userC = { username: "pinned-user", email: "pinned-user@example.com" };
const userD = { username: "rollback-user", email: "rollback-user@example.com" };
// The app password every user gets through the API.
const { password } = identity();

let metadata: JourneyMetadata & { localRuntimeUrl: string };
let client: ZitadelApi;
let projectId: string;
let objectType: string;
let revision1: string;
let revision2: string;
let revision3: string;
type UserRecord = Awaited<ReturnType<ZitadelApi["getUser"]>>;
let recordA: UserRecord;
let recordB: UserRecord;
let recordC: UserRecord;
let recordD: UserRecord;
/** The schema file the first deploy applied, which the rollback deploys again. */
let schemaA: string;

/**
 * Applies `.zitadel/` to the project's primary origins. Setup registered the
 * app's own dev URL as one, so the configuration is what the browser's
 * sign-in is served. `force` saves over changes made through the API.
 */
async function deploy(message: string, force = false): Promise<void> {
  const args = ["deploy", "-m", message, "--non-interactive", "--json"];
  await runCli(metadata, force ? [...args, "--force"] : args);
}

/** The schema revision the live configuration serves. */
async function servedRevision(): Promise<string | undefined> {
  const live = await client.getConfiguration(projectId);
  return live.resources.find((resource) => resource.kind === "schema")?.revision_id;
}

test.beforeAll(async () => {
  metadata = await journeyMetadataOrSkip();
  test.skip(!mockUrl, "mock OIDC provider not started");
  const secret = JSON.parse(await readFile(join(metadata.appDir, ".zitadel/secret"), "utf8")) as {
    project_id: string;
    project_secret: string;
  };
  projectId = secret.project_id;
  client = createZitadelApi(
    new ZitadelClient({
      baseUrl: metadata.localRuntimeUrl,
      token: secret.project_secret,
    }),
  );
});

test("enables the mock provider", async () => {
  await runCli(
    metadata,
    [
      "connection",
      "add",
      "oidc",
      "--non-interactive",
      "--json",
      "--slug",
      OIDC_MOCK_SLUG,
      "--display-name",
      "Mock IdP",
      "--issuer",
      mockUrl,
      "--client-id",
      OIDC_MOCK_CLIENT_ID,
    ],
    OIDC_MOCK_CLIENT_SECRET,
  );
  await deploy("enable the mock provider");

  schemaA = await readFile(schemaFile(), "utf8");
  objectType = (await readSchemaFile()).objectType as string;
  revision1 = await latestRevision();
});

test("registers user A through the provider on revision 1", async ({ page }) => {
  recordA = await registerThroughProvider(page, userA, revision1);
});

test("deploys revision 2", async () => {
  await addSchemaProperty("company");
  await deploy("add company to the user schema");

  revision2 = await latestRevision();
  expect(revision2).not.toBe(revision1);

  // The flow names the schema by objectType, so the deployed configuration
  // decides which revision it runs on: revision 2 from now on.
  const flows = await client.listFlowDefinitions(projectId, { revisions: "latest" });
  expect(flows.flow_definitions.length).toBeGreaterThan(0);
  for (const flow of flows.flow_definitions) {
    expect(flow.flow_definition.user_schema).toBe(objectType);
  }
});

test("registers user B through the provider on revision 2", async ({ page }) => {
  recordB = await registerThroughProvider(page, userB, revision2);
});

test("serves revision 3 saved through the API", async () => {
  await addSchemaProperty("department");
  // Saved through the API, as an integration might: a save goes live, so
  // the app's origin serves it at once.
  await client.publishSchema(
    projectId,
    (await readSchemaFile()) as Parameters<ZitadelApi["publishSchema"]>[1],
  );

  revision3 = await latestRevision();
  expect(revision3).not.toBe(revision2);
  expect(await servedRevision()).toBe(revision3);
});

test("registers user C through the provider on revision 3", async ({ page }) => {
  recordC = await registerThroughProvider(page, userC, revision3);
});

test("all sign in with the password", async ({ page }) => {
  await expectPasswordSignIns(page, [userA, userB, userC]);
});

test("all sign in through the provider", async ({ page }) => {
  await expectProviderSignIns(page, [userA, userB, userC]);
});

test("user records are unchanged", async () => {
  await expectRecordsUnchanged([
    [recordA, revision1],
    [recordB, revision2],
    [recordC, revision3],
  ]);
});

test("rolls back by deploying the first schema file again", async () => {
  // A rollback is the earlier files deployed again, as `git revert` would
  // leave them. The same document is the same revision, so revision 1 is
  // served again. Revision 3 came through the API since the files last
  // saved the schema, so the deploy asks before it saves over it.
  await writeFile(schemaFile(), schemaA);
  const refused = await runCliFailing(metadata, [
    "deploy",
    "-m",
    "roll back to the first user schema",
    "--non-interactive",
    "--json",
  ]);
  expect(refused.code).toBe("E_CONFIRMATION_REQUIRED");
  expect(await servedRevision()).toBe(revision3);

  await deploy("roll back to the first user schema", true);
  expect(await servedRevision()).toBe(revision1);
});

test("registers user D through the provider on revision 1 after the rollback", async ({ page }) => {
  recordD = await registerThroughProvider(page, userD, revision1);
});

test("all sign in with the password after the rollback", async ({ page }) => {
  await expectPasswordSignIns(page, [userA, userB, userC, userD]);
});

test("all sign in through the provider after the rollback", async ({ page }) => {
  await expectProviderSignIns(page, [userA, userB, userC, userD]);
});

test("the rollback changed no user record", async () => {
  await expectRecordsUnchanged([
    [recordA, revision1],
    [recordB, revision2],
    [recordC, revision3],
    [recordD, revision1],
  ]);
});

async function expectPasswordSignIns(page: Page, users: { email: string }[]): Promise<void> {
  for (const user of users) {
    await gotoLogin(page);
    await loginWithPassword(page, { email: user.email, password });
    await expectSignedIn(page);
    await logout(page);
  }
}

async function expectProviderSignIns(page: Page, users: { username: string }[]): Promise<void> {
  for (const user of users) {
    // A linked user goes straight to done: no collection step.
    await signInAtProvider(page, user.username);
    await expectSignedIn(page);
    await logout(page);
  }
}

/** Each user still has the revision, attributes and update time it was recorded with. */
async function expectRecordsUnchanged(expected: (readonly [UserRecord, string])[]): Promise<void> {
  for (const [record, revision] of expected) {
    const now = await client.getUser(projectId, record.id);
    expect(now.schema).toBe(revision);
    expect(now.attributes).toEqual(record.attributes);
    expect(now.metadata.updated_at).toBe(record.metadata.updated_at);
  }
}

function schemaFile(): string {
  return join(metadata.appDir, ".zitadel/schemas/default-human-user.json");
}

async function readSchemaFile(): Promise<Record<string, unknown>> {
  return JSON.parse(await readFile(schemaFile(), "utf8")) as Record<string, unknown>;
}

/** Adds an optional string attribute to the schema file, for the next build to publish. */
async function addSchemaProperty(name: string): Promise<void> {
  const schema = await readSchemaFile();
  const properties = schema.properties as Record<string, unknown>;
  properties[name] = { type: "string" };
  await writeFile(schemaFile(), `${JSON.stringify(schema, null, 2)}\n`);
}

async function latestRevision(): Promise<string> {
  const latest = await client.listSchemas(projectId, {
    object_type: objectType,
    revisions: "latest",
  });
  expect(latest.schemas).toHaveLength(1);
  return latest.schemas[0]?.id ?? "";
}

/** Clicks the provider button on the app's sign-in page and signs in at the mock. */
async function signInAtProvider(page: Page, username: string): Promise<void> {
  await gotoLogin(page);
  await page.getByTestId(`zitadel-sso-provider-${OIDC_MOCK_SLUG}`).click();
  // The mock keeps no session, so it shows its form every time.
  await page.waitForURL(/\/login\/username/);
  await page.locator("#username").fill(username);
  await page.locator("#password").fill(mockPassword);
  await page.getByRole("button", { name: "Login" }).click();
}

/**
 * Registers a new user through the provider, checks it landed on `revision`,
 * sets its app password and signs out. Returns the record after the password
 * is set, for the last test to compare against.
 */
async function registerThroughProvider(
  page: Page,
  user: { username: string; email: string },
  revision: string,
): Promise<UserRecord> {
  await signInAtProvider(page, user.username);
  await expectSignedIn(page);

  const { users } = await client.queryUsers(projectId, { limit: 100 });
  const created = users.find((candidate) => candidate.identifier === user.email);
  if (!created) throw new Error(`${user.email} was not created`);
  expect(created.schema).toBe(revision);
  await client.setUserPassword(projectId, created.id, { password });

  await logout(page);
  return client.getUser(projectId, created.id);
}
