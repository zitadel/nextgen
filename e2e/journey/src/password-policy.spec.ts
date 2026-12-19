import { randomUUID } from "node:crypto";
import { readFile, rm, writeFile } from "node:fs/promises";
import { join } from "node:path";

import { expect, test, type Page } from "@playwright/test";
import {
  clickFlowAction,
  fillFlowField,
  flowField,
  identity,
  loginWithPassword,
  registerWithPassword,
} from "@zitadel/testing/playwright";

import {
  expectSignedIn,
  gotoLogin,
  type JourneyMetadata,
  journeyMetadataOrSkip,
  logout,
  registrationProfile,
  runCli,
  runCliFailing,
} from "./support";

/**
 * The password policy a deploy applies is the one sign-up enforces. Setup
 * writes `.zitadel/policies/password.json` and deploys it, so
 * a fresh app refuses a password below its minimum. `zitadel policy test`
 * answers as the live sign-up does and refuses an expectation that cannot
 * pass. Deploying a higher minimum and a maximum bounds new passwords from
 * both sides, and leaves existing ones signing in; `policy test` checks the
 * history depth deployed with them, which no sign-up can reach because a new
 * user has no history; a dry run of a change applies nothing; deploying the
 * earlier file again brings the earlier minimum back; deploying the policy
 * with no settings switches its rules off. A deploy never removes what the
 * folder does not hold, so deleting the file would leave the policy live.
 * Its own Playwright project runs it last, because it leaves the app with
 * every password rule off.
 */
test.describe.configure({ mode: "serial" });
test.setTimeout(180_000);

const POLICY = ".zitadel/policies/password.json";
const POLICY_TEST = ".zitadel/policies/password.test.json";

let metadata: JourneyMetadata & { localRuntimeUrl: string };
/** The default configuration's minimum, which the first deploy made live before the spec starts. */
let defaultMinimum: number;
let raisedMinimum: number;
let maximum: number;
/** How many earlier passwords a user may not set again, once deployed. */
const HISTORY_DEPTH = 2;
/** A user who registered under the default minimum, with a password exactly that long. */
const earlyUser = { email: identity().email, password: "" };
/** The policy file the first deploy made live, which the rollback deploys again. */
let defaultPolicy: string;

test.beforeAll(async () => {
  metadata = await journeyMetadataOrSkip();
  defaultPolicy = await readFile(join(metadata.appDir, POLICY), "utf8");
  const policy = await readPolicy();
  defaultMinimum = policy.config.min_length ?? 0;
  expect(defaultMinimum, "the default configuration sets a minimum length").toBeGreaterThan(1);
  raisedMinimum = defaultMinimum + 5;
  maximum = raisedMinimum + 5;
  earlyUser.password = passwordOf(defaultMinimum);
});

test("policy test answers as the deployed policy does", async () => {
  await writePolicyTest([
    {
      name: "one character short is refused",
      input: { password: passwordOf(defaultMinimum - 1) },
      expect: { allowed: false, violations: ["min_length"] },
    },
    {
      name: "exactly the minimum is allowed",
      input: { password: passwordOf(defaultMinimum) },
      expect: { allowed: true },
    },
  ]);

  const envelope = (await runCli(metadata, ["policy", "test", "--non-interactive", "--json"])) as {
    data: { passed: number; failed: number };
  };
  expect(envelope.data).toMatchObject({ passed: 2, failed: 0 });
});

test("policy test refuses an expectation the policy cannot meet", async () => {
  await writePolicyTest([
    {
      name: "one character short is wrongly expected to pass",
      input: { password: passwordOf(defaultMinimum - 1) },
      expect: { allowed: true },
    },
  ]);

  const envelope = await runCliFailing(metadata, ["policy", "test", "--non-interactive", "--json"]);
  expect(envelope.code).toBe("E_VALIDATION");
  expect(envelope.details).toMatchObject({ passed: 0, failed: 1 });

  await rm(join(metadata.appDir, POLICY_TEST));
});

test("sign-up refuses a password below the default minimum and takes one at it", async ({
  page,
}) => {
  await expectRefused(
    page,
    earlyUser.email,
    passwordOf(defaultMinimum - 1),
    tooShort(defaultMinimum),
  );
  await submitPassword(page, earlyUser.password);
  await expectSignedIn(page);
  await logout(page);
});

test("a deployed higher minimum and a maximum apply to new passwords", async ({ page }) => {
  await setPolicy({
    min_length: raisedMinimum,
    max_length: maximum,
    history_depth: HISTORY_DEPTH,
  });
  await deploy("raise the password minimum, cap the length and keep a history");

  const { email } = identity();
  await expectRefused(page, email, passwordOf(defaultMinimum), tooShort(raisedMinimum));
  await submitPassword(page, passwordOf(maximum + 1));
  await expect(page.getByText(tooLong(maximum)).first()).toBeVisible();
  await submitPassword(page, passwordOf(maximum));
  await expectSignedIn(page);
  await logout(page);
});

test("policy test refuses a password reused within the deployed history depth", async () => {
  const password = passwordOf(raisedMinimum);
  await writePolicyTest([
    {
      name: "the password before the current one is refused",
      input: { password },
      facts: { self_service: true, history_matches: [false, true] },
      expect: { allowed: false, violations: ["history_depth"] },
    },
    {
      name: "a password older than the history depth is allowed",
      input: { password },
      facts: { self_service: true, history_matches: [false, false, true] },
      expect: { allowed: true },
    },
    {
      name: "an administrator's set skips the history",
      input: { password },
      facts: { self_service: false, history_matches: [true] },
      expect: { allowed: true },
    },
  ]);

  const envelope = (await runCli(metadata, ["policy", "test", "--non-interactive", "--json"])) as {
    data: { passed: number; failed: number };
  };
  expect(envelope.data).toMatchObject({ passed: 3, failed: 0 });

  await rm(join(metadata.appDir, POLICY_TEST));
});

test("a password set under the earlier minimum still signs in", async ({ page }) => {
  await gotoLogin(page);
  await loginWithPassword(page, earlyUser);
  await expectSignedIn(page);
  await logout(page);
});

test("a lower minimum checked with a dry run does not apply", async ({ page }) => {
  await setPolicy({ min_length: defaultMinimum - 1 });
  await runCli(metadata, [
    "deploy",
    "--dry-run",
    "-m",
    "lower the password minimum",
    "--non-interactive",
    "--json",
  ]);

  await expectRefused(page, identity().email, passwordOf(defaultMinimum), tooShort(raisedMinimum));
});

test("deploying the earlier policy file again brings the default minimum back", async ({
  page,
}) => {
  // A rollback is the earlier files deployed again, as `git revert` would
  // leave them.
  await writeFile(join(metadata.appDir, POLICY), defaultPolicy);
  await deploy("roll back the password policy");

  const { email } = identity();
  await expectRefused(page, email, passwordOf(defaultMinimum - 1), tooShort(defaultMinimum));
  await submitPassword(page, passwordOf(defaultMinimum));
  await expectSignedIn(page);
  await logout(page);
});

test("deploying the policy with no settings switches it off", async ({ page }) => {
  // A setting left out is off, so an empty config switches every rule off.
  const policy = await readPolicy();
  await writeFile(
    join(metadata.appDir, POLICY),
    `${JSON.stringify({ ...policy, config: {} }, null, 2)}\n`,
  );
  await deploy("switch the password policy off");

  await gotoLogin(page);
  await registerWithPassword(page, {
    email: identity().email,
    password: passwordOf(4),
    profile: registrationProfile,
  });
  await expectSignedIn(page);
  await logout(page);
});

/** A password of exactly `length` characters, unique per call. */
function passwordOf(length: number): string {
  const unique = `Pw!${randomUUID().replaceAll("-", "")}`;
  return unique.padEnd(length, "x").slice(0, length);
}

type PasswordPolicyConfig = { min_length?: number; max_length?: number; history_depth?: number };

async function readPolicy(): Promise<{ config: PasswordPolicyConfig }> {
  return JSON.parse(await readFile(join(metadata.appDir, POLICY), "utf8")) as {
    config: PasswordPolicyConfig;
  };
}

/** Sets settings in the policy file, keeping the others, as a developer edits `.zitadel/`. */
async function setPolicy(config: PasswordPolicyConfig): Promise<void> {
  const policy = await readPolicy();
  Object.assign(policy.config, config);
  await writeFile(join(metadata.appDir, POLICY), `${JSON.stringify(policy, null, 2)}\n`);
}

async function writePolicyTest(cases: unknown[]): Promise<void> {
  const file = { policy: "password", cases };
  await writeFile(join(metadata.appDir, POLICY_TEST), `${JSON.stringify(file, null, 2)}\n`);
}

/** Applies `.zitadel/` to the project's primary origins. */
async function deploy(message: string): Promise<void> {
  await runCli(metadata, ["deploy", "-m", message, "--non-interactive", "--json"]);
}

/**
 * The refusal "Password must be at least N characters.", not the field's hint
 * "At least N characters.", which shows before anything is submitted.
 */
function tooShort(minimum: number): RegExp {
  return new RegExp(`must be at least ${minimum} characters`, "i");
}

/** The refusal "Password must be at most N characters." */
function tooLong(maximum: number): RegExp {
  return new RegExp(`must be at most ${maximum} characters`, "i");
}

/**
 * Starts a password registration with a password the policy refuses, and
 * checks the step stays, showing the refusal. The page is left on that step.
 */
async function expectRefused(page: Page, email: string, password: string, refusal: RegExp) {
  await gotoLogin(page);
  await registerWithPassword(page, { email, password, profile: registrationProfile });
  await expect(page.getByText(refusal).first()).toBeVisible();
  // Still on the password step: the refusal kept the user from signing up.
  await expect(flowField(page, "password", { label: /password/i })).toBeVisible();
  await expect(page).not.toHaveURL(/\/profile(?:[/?#]|$)/);
}

/** Replaces the password on the current step and submits it. */
async function submitPassword(page: Page, password: string): Promise<void> {
  await fillFlowField(page, "password", password, { label: /password/i });
  await clickFlowAction(page, "submit");
}
