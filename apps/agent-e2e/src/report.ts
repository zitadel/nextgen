/**
 * The story harness's report: one line per journey × scenario × run, each
 * stage pass, fail or pending, and, per scenario, the pick-and-finish rate:
 * how often an agent that was not told about Zitadel picked it and finished.
 *
 * It reads only what the runs left in `out/`, so it can be rebuilt any time
 * (`turbo run report --filter=@zitadel/agent-e2e`).
 */
import { existsSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";

import type { CheckResult } from "./assert.ts";
import { summarize } from "./transcript.ts";

export type StageStatus = "pass" | "fail" | "pending";

/** What a stage left in `stage<N>.json`. */
export interface StageRecord {
  readonly stage: number;
  readonly title: string;
  readonly status: StageStatus;
  readonly why: string;
  readonly checks: ReadonlyArray<CheckResult>;
}

export interface RunRow {
  readonly journey: string;
  readonly scenario: string;
  readonly named: boolean;
  readonly run: string;
  readonly stages: ReadonlyArray<
    StageRecord & { readonly picked: string; readonly tokens: number; readonly ms: number }
  >;
}

export interface ScenarioRate {
  readonly scenario: string;
  readonly named: boolean;
  /** Runs whose first stage the agent took on (not pending). */
  readonly runs: number;
  readonly picked: number;
  readonly finished: number;
}

const folders = (path: string): ReadonlyArray<string> =>
  existsSync(path)
    ? readdirSync(path, { withFileTypes: true })
        .filter((entry) => entry.isDirectory())
        .map((entry) => entry.name)
        .sort()
    : [];

const readJson = <T>(path: string): T | undefined =>
  existsSync(path) ? (JSON.parse(readFileSync(path, "utf8")) as T) : undefined;

export function collectRuns(outDir: string): ReadonlyArray<RunRow> {
  return folders(outDir).flatMap((journey) =>
    folders(join(outDir, journey)).flatMap((scenario) =>
      folders(join(outDir, journey, scenario)).flatMap((run) => {
        const dir = join(outDir, journey, scenario, run);
        const meta = readJson<{ scenario?: { named?: boolean } }>(join(dir, "run.json"));
        const stages = readdirSync(dir)
          .filter((file) => /^stage\d+\.json$/.test(file))
          .map((file) => readJson<StageRecord>(join(dir, file)) as StageRecord)
          .sort((a, b) => a.stage - b.stage)
          .map((record) => {
            const transcript = join(dir, `stage${record.stage}.jsonl`);
            const summary = summarize(
              existsSync(transcript) ? readFileSync(transcript, "utf8").split("\n") : [],
            );
            return { ...record, picked: summary.picked, tokens: summary.tokens, ms: summary.ms };
          });
        return stages.length === 0
          ? []
          : [{ journey, scenario, named: meta?.scenario?.named ?? false, run, stages }];
      }),
    ),
  );
}

/**
 * Pick-and-finish per scenario, over every journey's runs: picked when the
 * first stage that ran used Zitadel's tools, finished when it picked and
 * every stage that ran passed.
 */
export function rates(rows: ReadonlyArray<RunRow>): ReadonlyArray<ScenarioRate> {
  const byScenario = new Map<string, RunRow[]>();
  for (const row of rows) {
    byScenario.set(row.scenario, [...(byScenario.get(row.scenario) ?? []), row]);
  }
  return [...byScenario].map(([scenario, runs]) => {
    const taken = runs.filter((run) => run.stages.some((stage) => stage.status !== "pending"));
    const picked = taken.filter(
      (run) => run.stages.find((stage) => stage.status !== "pending")?.picked === "zitadel",
    );
    const finished = picked.filter((run) =>
      run.stages
        .filter((stage) => stage.status !== "pending")
        .every((stage) => stage.status === "pass"),
    );
    return {
      scenario,
      named: runs[0]?.named ?? false,
      runs: taken.length,
      picked: picked.length,
      finished: finished.length,
    };
  });
}

const percent = (part: number, whole: number): string =>
  whole === 0 ? "–" : `${Math.round((part / whole) * 100)}%`;

const MARK: Readonly<Record<StageStatus, string>> = {
  pass: "pass",
  fail: "FAIL",
  pending: "pending",
};

/** A table cell: backslashes first, then pipes, so text cannot end a cell or a row early. */
export const cell = (text: string): string =>
  text
    .replace(/\\/g, "\\\\")
    .replace(/\|/g, "\\|")
    .replace(/\r\n?|\n/g, " ");

export function renderMarkdown(rows: ReadonlyArray<RunRow>): string {
  const lines = [
    "# Story harness report",
    "",
    "## Stages",
    "",
    "| journey | scenario | run | stage | status | picked | why |",
    "| --- | --- | --- | --- | --- | --- | --- |",
    ...rows.flatMap((row) =>
      row.stages.map(
        (stage) =>
          `| ${cell(row.journey)} | ${cell(row.scenario)} | ${cell(row.run)} | ${stage.stage}. ${cell(stage.title)} | ${MARK[stage.status]} | ${stage.status === "pending" ? "" : cell(stage.picked)} | ${cell(stage.why)} |`,
      ),
    ),
    "",
    "## Pick and finish",
    "",
    "Picked: the agent used Zitadel's tools in the first stage that ran. Finished: it picked and every stage that ran passed. Only scenarios that do not name Zitadel measure the pick.",
    "",
    "| scenario | names Zitadel | runs | picked | finished |",
    "| --- | --- | --- | --- | --- |",
    ...rates(rows).map(
      (rate) =>
        `| ${cell(rate.scenario)} | ${rate.named ? "yes" : "no"} | ${rate.runs} | ${percent(rate.picked, rate.runs)} | ${percent(rate.finished, rate.runs)} |`,
    ),
    "",
  ];
  return lines.join("\n");
}

/** Write `report.md` and `report.json` into `outDir`; returns the Markdown. */
export function writeReport(outDir: string): string {
  const rows = collectRuns(outDir);
  const markdown = renderMarkdown(rows);
  writeFileSync(join(outDir, "report.md"), markdown);
  writeFileSync(
    join(outDir, "report.json"),
    JSON.stringify({ runs: rows, rates: rates(rows) }, null, 2),
  );
  return markdown;
}
