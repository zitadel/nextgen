import { cp, mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterAll, beforeAll, describe, expect, it } from "vitest";

import {
  base,
  expectedVerdict,
  intent,
  promised,
  returning,
  scenarios,
  traps,
  type Scenario,
} from "../../examples/checks/scenarios";
import { bootLocalServer } from "../../src/lifecycle";
import {
  listChecks,
  runChecks,
  type CheckReport,
  type CheckStatus,
  type ListedCheck,
} from "../../src/checks/index";

const serverBinary = process.env.ZITADEL_SERVER_BINARY;

// Run via `turbo run test:integration --filter=@zitadel/testing`: the task
// builds the server binary and the CLI, and injects ZITADEL_SERVER_BINARY.
describe.skipIf(!serverBinary)("login outcome checks (real instance)", () => {
  let server: Awaited<ReturnType<typeof bootLocalServer>>;

  beforeAll(async () => {
    server = await bootLocalServer();
  });

  afterAll(async () => {
    await server?.stop();
  });

  it.each([...scenarios, ...traps, ...intent, ...returning, ...promised])(
    "$id: $change",
    async (scenario) => {
      const { report, listed } = await run(scenario, server.baseUrl);
      expectListedAsRun(listed, report);
      const titles = (status: CheckStatus) =>
        report.results.filter((result) => result.status === status).map((result) => result.title);
      expectTitles(titles("failed"), scenario.fails);
      expectTitles(titles("unverified"), scenario.unverified ?? []);
      expect([...report.accepted].sort()).toEqual([...(scenario.accepted ?? [])].sort());
      const warned = report.results
        .filter((result) => result.status === "passed" && result.warnings.length > 0)
        .map((result) => result.id);
      expect(warned).toEqual(expect.arrayContaining(scenario.warns ?? []));
      for (const part of scenario.passes ?? []) {
        expect(titles("passed").some((title) => title.includes(part))).toBe(true);
      }
      expect(report.verdict).toBe(expectedVerdict(scenario));
    },
  );
});

/** Exactly the expected checks, each named by a part of its title. */
function expectTitles(actual: string[], parts: string[]): void {
  expect(actual).toHaveLength(parts.length);
  for (const part of parts) {
    expect(actual.some((title) => title.includes(part))).toBe(true);
  }
}

/**
 * What `listChecks` says a run checks is what the run checked: every check
 * the run reports is listed under the same id and group, in the run's order,
 * and every listed check that does not wait on another one ran.
 *
 * A stale accept is reported by the run alone, as `accept:<id>`. Listed and
 * not run are the checks that wait on a person who got in: signing in again
 * after a sign-up, everyone on the way back, and whoever the list itself says
 * is left out. A refused apply ends the run, so nothing after it is expected
 * either.
 */
function expectListedAsRun(listed: ListedCheck[], report: CheckReport): void {
  const ran = report.results.filter((result) => !result.id.startsWith("accept:"));
  const groupOf = new Map(listed.map((check) => [check.id, check.group]));
  for (const result of ran) {
    expect(groupOf.get(result.id), `${result.id} is listed`).toBe(result.group);
  }
  const order = listed.map((check) => check.id);
  const positions = ran.map((result) => order.indexOf(result.id));
  expect(positions, "the list is in the run's order").toEqual([...positions].sort((a, b) => a - b));
  const applied = ran
    .filter((result) => result.group === "apply")
    .every((result) => result.status === "passed");
  if (applied) {
    const waits = /^(signin:|revert:(new|existing|profile):)/;
    const expected = listed
      .filter((check) => !waits.test(check.id))
      .filter((check) => !check.notes.some((note) => note.startsWith("Left out when")))
      .map((check) => check.id);
    expect(ran.map((result) => result.id)).toEqual(expect.arrayContaining(expected));
  }
}

async function run(
  scenario: Scenario,
  baseUrl: string,
): Promise<{ report: CheckReport; listed: ListedCheck[] }> {
  const dir = await copyOfBase();
  const before = scenario.before ? await copyOfBase() : base;
  try {
    if (scenario.before) {
      await scenario.before(before);
    }
    await scenario.edit(dir);
    const baselineDir = scenario.alone ? undefined : before;
    const listed = await listChecks({ configDir: dir, baselineDir, revert: scenario.revert });
    const report = await runChecks({
      configDir: dir,
      baselineDir,
      baseUrl,
      accept: scenario.accept,
      revert: scenario.revert,
    });
    return { report, listed };
  } finally {
    await rm(dir, { recursive: true, force: true });
    if (before !== base) {
      await rm(before, { recursive: true, force: true });
    }
  }
}

async function copyOfBase(): Promise<string> {
  const dir = await mkdtemp(join(tmpdir(), "checks-test-"));
  await cp(base, dir, { recursive: true });
  return dir;
}
