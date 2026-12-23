/**
 * Runs the login outcome checks on changes to one project and prints what
 * each would tell the developer or agent who made it: a good and a broken
 * version of three everyday edits, the traps, changes that take something
 * away on purpose, changes that lock out returning users, and changes in a
 * project that promises things about its login.
 *
 *   ZITADEL_SERVER_BINARY=… pnpm exec tsx examples/checks/demo.ts [--calls | --app] [id …]
 *
 * With `--calls` the same people go through the sign-in calls an app's server
 * makes, and with `--app` through the pages of `app.mjs`, an app that draws its
 * own login, in a browser.
 */
import { cp, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { bootLocalServer } from "../../src/lifecycle";
import { formatReport, runChecks } from "../../src/checks/index";
import { base, intent, promised, returning, scenarios, traps, type Scenario } from "./scenarios";

const only = process.argv.slice(2).filter((argument) => !argument.startsWith("--"));
const calls = process.argv.includes("--calls");
const app = process.argv.includes("--app") && {
  command: `node ${JSON.stringify(join(import.meta.dirname, "app.mjs"))}`,
  sign_in: "/sign-in",
  sign_up: "/sign-up",
  account: "/account",
};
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
    if (app) {
      const file = join(dir, ".zitadel/checks.json");
      const own = JSON.parse(await readFile(file, "utf8").catch(() => "{}")) as object;
      await writeFile(file, JSON.stringify({ ...own, app }));
    }
    return await runChecks({
      configDir: dir,
      baselineDir: scenario.alone ? undefined : before,
      baseUrl,
      accept: scenario.accept,
      revert: scenario.revert,
      login: calls ? "calls" : undefined,
    });
  } finally {
    await rm(dir, { recursive: true, force: true });
    if (before !== base) {
      await rm(before, { recursive: true, force: true });
    }
  }
}

async function copyOfBase(label: string): Promise<string> {
  const dir = await mkdtemp(join(tmpdir(), `checks-demo-${label}-`));
  await cp(base, dir, { recursive: true });
  return dir;
}
