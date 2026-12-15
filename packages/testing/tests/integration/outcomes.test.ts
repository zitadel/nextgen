import { cp, mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterAll, beforeAll, describe, expect, it } from "vitest";

import {
  base,
  intent,
  scenarios,
  traps,
  type Scenario,
} from "../../examples/login-outcomes/scenarios";
import { bootLocalServer } from "../../src/lifecycle";
import { runOutcomeChecks } from "../../src/outcomes/index";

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

  it.each([...scenarios, ...traps, ...intent])("$id: $change", async (scenario) => {
    const report = await run(scenario, server.baseUrl);
    const failed = report.results.filter((result) => !result.ok).map((result) => result.title);
    expect(failed).toHaveLength(scenario.fails.length);
    for (const title of scenario.fails) {
      expect(failed.some((candidate) => candidate.includes(title))).toBe(true);
    }
    const unchecked = report.results
      .filter((result) => result.unchecked)
      .map((result) => result.title);
    if (scenario.unchecked) {
      expect(unchecked.some((title) => title.includes(scenario.unchecked ?? ""))).toBe(true);
    } else {
      expect(unchecked).toEqual([]);
    }
    expect(report.ok).toBe(scenario.fails.length === 0);
  });
});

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
      baselineDir: before,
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
