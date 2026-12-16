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
} from "../../examples/login-outcomes/scenarios";
import { bootLocalServer } from "../../src/lifecycle";
import { runOutcomeChecks, type CheckStatus } from "../../src/outcomes/index";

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
      const report = await run(scenario, server.baseUrl);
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

async function run(scenario: Scenario, baseUrl: string) {
  const dir = await copyOfBase();
  const before = scenario.before ? await copyOfBase() : base;
  try {
    if (scenario.before) {
      await scenario.before(before);
    }
    await scenario.edit(dir);
    return await runOutcomeChecks({
      configDir: dir,
      baselineDir: scenario.alone ? undefined : before,
      baseUrl,
      accept: scenario.accept,
      revert: scenario.revert,
    });
  } finally {
    await rm(dir, { recursive: true, force: true });
    if (before !== base) {
      await rm(before, { recursive: true, force: true });
    }
  }
}

async function copyOfBase(): Promise<string> {
  const dir = await mkdtemp(join(tmpdir(), "login-outcomes-test-"));
  await cp(base, dir, { recursive: true });
  return dir;
}
