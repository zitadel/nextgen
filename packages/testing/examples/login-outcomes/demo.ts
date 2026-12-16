/**
 * Runs the login outcome checks on changes to one project and prints what
 * each would tell the developer or agent who made it: a good and a broken
 * version of three everyday edits, the traps, changes that take something
 * away on purpose, changes that lock out returning users, and changes in a
 * project that promises things about its login.
 *
 *   ZITADEL_SERVER_BINARY=… pnpm exec tsx examples/login-outcomes/demo.ts [id …]
 */
import { cp, mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { bootLocalServer } from "../../src/lifecycle";
import { runOutcomeChecks } from "../../src/outcomes/checks";
import { formatReport } from "../../src/outcomes/report";
import { base, intent, promised, returning, scenarios, traps, type Scenario } from "./scenarios";

const only = process.argv.slice(2);
const server = await bootLocalServer();
const summary: string[] = [];
try {
  for (const scenario of [...scenarios, ...traps, ...intent, ...returning, ...promised].filter(
    (candidate) => only.length === 0 || only.includes(candidate.id),
  )) {
    const report = await run(scenario, server.baseUrl);
    process.stdout.write(`\n━━ ${scenario.id}. ${scenario.change}\n\n${formatReport(report)}\n`);
    const { failed, unverified } = report.counts;
    const outcome = {
      passed: "pass",
      failed: `FAIL (${failed})`,
      unverified: `NOT VERIFIED (${unverified})`,
    }[report.verdict];
    summary.push(`${scenario.id.padEnd(3)} ${outcome}  ${scenario.change}`);
  }
} finally {
  await server.stop();
}
process.stdout.write(`\n━━ Summary\n${summary.join("\n")}\n`);

async function run(scenario: Scenario, baseUrl: string) {
  const dir = await copyOfBase(`${scenario.id}-change`);
  const before = scenario.before ? await copyOfBase(`${scenario.id}-before`) : base;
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

async function copyOfBase(label: string): Promise<string> {
  const dir = await mkdtemp(join(tmpdir(), `login-outcomes-${label}-`));
  await cp(base, dir, { recursive: true });
  return dir;
}
