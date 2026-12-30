import { afterAll, beforeAll, describe, expect, it } from "vitest";

import { all, expectedVerdict, scenarioDirs, type Scenario } from "../../examples/checks/scenarios";
import { bootLocalServer } from "../../src/lifecycle";
import {
  listChecks,
  runChecks,
  type CheckReport,
  type CheckResult,
  type ListedCheck,
} from "../../src/checks/index";

const serverBinary = process.env.ZITADEL_SERVER_BINARY;

// Run via `turbo run test:integration --filter=@zitadel/testing`: the task
// builds the server binary and the CLI, and injects ZITADEL_SERVER_BINARY.
// The tests go side by side: each run has a project of its own on the server.
describe.skipIf(!serverBinary)("login outcome checks (real instance)", { concurrent: true }, () => {
  let server: Awaited<ReturnType<typeof bootLocalServer>>;

  beforeAll(async () => {
    server = await bootLocalServer();
  });

  afterAll(async () => {
    await server?.stop();
  });

  it.each(all)("$id: $change", async (scenario) => {
    const { report, listed } = await run(scenario, server.baseUrl, "flow");
    expectListedAsRun(listed, report);
    expectOutcome(report.results, report, scenario);
    expect(report.verdict).toBe(expectedVerdict(scenario));
  });

  // The same people on the calls an app's server makes. What comes out
  // differently there is written down with the scenario.
  it.each(all)("over the sign-in calls, $id: $change", async (scenario) => {
    const { report, listed } = await run(scenario, server.baseUrl, "calls");
    expect(report.login).toBe("calls");
    expectListedAsRun(listed, report);
    const expected = { ...scenario, ...scenario.overCalls };
    // A server whose calls know no identity provider cannot answer for one.
    const providers = !report.results.some((result) =>
      `${result.explanation} ${result.reason}`.includes(NO_PROVIDERS),
    );
    if (providers) {
      expectOutcome(report.results, report, expected);
      expect(report.verdict).toBe(expectedVerdict(expected));
    } else {
      const about = (text: string) =>
        !/google|entra|microsoft|password connection|connection:password/i.test(text);
      expectOutcome(
        report.results.filter(({ id, title }) => about(id) && about(title)),
        { accepted: report.accepted.filter(about) },
        {
          fails: expected.fails.filter(about),
          unverified: expected.unverified?.filter(about),
          accepted: expected.accepted?.filter(about),
          warns: expected.warns?.filter(about),
          passes: expected.passes?.filter(about),
        },
      );
    }
  });
});

const NO_PROVIDERS = "do not know identity providers yet";

/** What came out of a run is what the scenario says, and nothing else failed. */
function expectOutcome(
  results: CheckResult[],
  { accepted }: Pick<CheckReport, "accepted">,
  expected: Pick<Scenario, "fails" | "unverified" | "accepted" | "warns" | "passes">,
): void {
  const titles = (status: CheckResult["status"]) =>
    results.filter((result) => result.status === status).map((result) => result.title);
  expectTitles(titles("failed"), expected.fails);
  expectTitles(titles("unverified"), expected.unverified ?? []);
  expect([...accepted].sort()).toEqual([...(expected.accepted ?? [])].sort());
  const warned = results
    .filter((result) => result.status === "passed" && result.warnings.length > 0)
    .map((result) => result.id);
  expect(warned).toEqual(expect.arrayContaining(expected.warns ?? []));
  for (const part of expected.passes ?? []) {
    expect(titles("passed").some((title) => title.includes(part))).toBe(true);
  }
}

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
  login: "flow" | "calls",
): Promise<{ report: CheckReport; listed: ListedCheck[] }> {
  const { remove, ...dirs } = await scenarioDirs(scenario);
  const { accept, revert } = scenario;
  try {
    return {
      listed: await listChecks({ ...dirs, revert, login }),
      report: await runChecks({ ...dirs, baseUrl, accept, revert, login }),
    };
  } finally {
    await remove();
  }
}
