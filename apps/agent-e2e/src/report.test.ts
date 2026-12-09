import { mkdirSync, mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import { cell, collectRuns, rates, renderMarkdown } from "./report.ts";

const zitadelTurn = [
  JSON.stringify({
    type: "assistant",
    message: { content: [{ type: "tool_use", name: "mcp__zitadel__getProject" }] },
  }),
  JSON.stringify({ type: "result", is_error: false, num_turns: 1 }),
].join("\n");

function run(
  out: string,
  journey: string,
  scenario: string,
  rep: string,
  stages: Array<[string, string]>,
) {
  const dir = join(out, journey, scenario, rep);
  mkdirSync(dir, { recursive: true });
  writeFileSync(join(dir, "run.json"), JSON.stringify({ scenario: { named: false } }));
  stages.forEach(([status, transcript], index) => {
    writeFileSync(
      join(dir, `stage${index + 1}.json`),
      JSON.stringify({ stage: index + 1, title: `s${index + 1}`, status, why: status, checks: [] }),
    );
    writeFileSync(join(dir, `stage${index + 1}.jsonl`), transcript);
  });
}

describe("the report", () => {
  it("rates pick-and-finish over runs that were not pending", () => {
    const out = mkdtempSync(join(tmpdir(), "story-report-"));
    run(out, "a", "opus", "r1", [["pass", zitadelTurn]]);
    run(out, "a", "opus", "r2", [["fail", zitadelTurn]]);
    run(out, "a", "opus", "r3", [["fail", ""]]);
    run(out, "b", "opus", "r1", [["pending", ""]]);
    const rows = collectRuns(out);
    expect(rates(rows)).toEqual([
      { scenario: "opus", named: false, runs: 3, picked: 2, finished: 1 },
    ]);
    const markdown = renderMarkdown(rows);
    expect(markdown).toContain("| b | opus | r1 | 1. s1 | pending |");
    expect(markdown).toContain("| opus | no | 3 | 67% | 33% |");
  });
});

describe("a table cell", () => {
  it("escapes backslashes before pipes, so a trailing backslash cannot unescape a pipe", () => {
    expect(cell("a\\|b")).toBe("a\\\\\\|b");
    expect(cell("ends with \\")).toBe("ends with \\\\");
  });

  it("keeps a cell on one line", () => {
    expect(cell("one\r\ntwo\nthree\rfour")).toBe("one two three four");
  });
});
