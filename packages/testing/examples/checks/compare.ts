/**
 * Sends the same people through the stored flow and through the sign-in calls
 * an app's server makes, for every change of `scenarios.ts`, and prints where
 * the two come to another answer.
 *
 *   ZITADEL_SERVER_BINARY=… pnpm exec tsx examples/checks/compare.ts [id …]
 */
import { bootLocalServer } from "../../src/lifecycle";
import type { CheckReport, CheckResult } from "../../src/checks/index";
import { all, runScenario, type Scenario } from "./scenarios";

const only = process.argv.slice(2);
const queue = all.filter(({ id }) => only.length === 0 || only.includes(id));
const total = queue.length;
const lines = new Map<string, string[]>();
let same = 0;
let refused = 0;

const server = await bootLocalServer();
try {
  const worker = async () => {
    for (let scenario = queue.shift(); scenario; scenario = queue.shift()) {
      const flow = await runScenario(scenario, server.baseUrl, { login: "flow" });
      const calls = await runScenario(scenario, server.baseUrl, { login: "calls" });
      lines.set(scenario.id, compare(scenario, flow, calls));
    }
  };
  await Promise.all([worker(), worker(), worker()]);
} finally {
  await server.stop();
}
for (const { id } of all) {
  process.stdout.write((lines.get(id) ?? []).map((line) => `${line}\n`).join(""));
}
process.stdout.write(`\n${same} of ${total} changes: the same answer to every check\n`);
if (refused > 0) {
  process.stdout.write(
    `${refused} of ${total} changes: nobody was sent, the server refused the configuration\n`,
  );
}

function compare(scenario: Scenario, flow: CheckReport, calls: CheckReport): string[] {
  const ids = [...new Set([...flow.results, ...calls.results].map(({ id }) => id))];
  const by = (report: CheckReport, id: string) => report.results.find((result) => result.id === id);
  // Somebody one of the two never lets in the way the check needs is no
  // difference as long as the other lets them in.
  const status = (report: CheckReport, id: string) => by(report, id)?.status ?? "passed";
  const differs = ids.filter((id) => status(flow, id) !== status(calls, id));
  if (differs.length === 0) {
    if ([flow, calls].some(({ results }) => results.every(({ group }) => group === "apply"))) {
      refused += 1;
    } else {
      same += 1;
    }
    return [];
  }
  return [
    `\n━━ ${scenario.id}. ${scenario.change}`,
    ...differs.flatMap((id) => [
      `  ${id}`,
      `      flow:  ${said(by(flow, id))}`,
      `      calls: ${said(by(calls, id))}`,
    ]),
  ];
}

function said(result: CheckResult | undefined): string {
  if (!result) {
    return "not checked";
  }
  const { status, explanation, reason } = result;
  return status === "passed" ? status : `${status}. ${explanation ?? reason ?? ""}`;
}
