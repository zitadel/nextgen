import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";

import { describe, expect, inject } from "vitest";

import { type CheckResult, substitute } from "../src/assert.ts";
import { loadJourney, type Stage } from "../src/journey.ts";
import type { StageRecord, StageStatus } from "../src/report.ts";
import { summarize } from "../src/transcript.ts";
import { test } from "./fixtures.ts";
import { runStageChecks } from "./support/checks.ts";
import { converse } from "./support/conversation.ts";
import { settings } from "./support/settings.ts";
import { runStep } from "./support/steps.ts";
import { Pending } from "./support/story.ts";

const journey = loadJourney(inject("journey"));
const stages = journey.stages.filter((stage) => settings.stages?.has(stage.id) ?? true);

/** A stage passes when nothing failed and something passed; all-pending is pending. */
function statusOf(checks: ReadonlyArray<CheckResult>): StageStatus {
  if (checks.some((check) => check.status === "fail")) {
    return "fail";
  }
  return checks.some((check) => check.status === "pass") ? "pass" : "pending";
}

const record = (
  results: string,
  stage: Stage,
  status: StageStatus,
  why: string,
  checks: ReadonlyArray<CheckResult>,
) => {
  const entry: StageRecord = { stage: stage.id, title: stage.title, status, why, checks };
  writeFileSync(join(results, `stage${stage.id}.json`), JSON.stringify(entry, null, 2));
};

/**
 * One scenario's run of a story journey. Each stage is judged on the live
 * server (and the app, where the stage names an app check), never on what the
 * agent said. A stage whose lane has not landed is recorded as pending with
 * the probe's evidence and shown as skipped with that reason, so nothing goes
 * missing in silence.
 */
describe(`${journey.story} story ${journey.storyStep}: ${journey.title}`, () => {
  let blocked: string | undefined;

  for (const stage of stages) {
    test(`stage ${stage.id}: ${stage.title}`, async ({ story, scenario, results, skip }) => {
      const pendingNow = story.pending ?? blocked;
      if (pendingNow !== undefined) {
        record(results, stage, "pending", pendingNow, []);
        skip(pendingNow);
      }
      try {
        for (const step of stage.prepare ?? []) {
          await runStep(step, story.context);
        }
        if (settings.agent === "solve") {
          for (const step of stage.solve ?? []) {
            await runStep(step, story.context);
          }
        } else if (stage.prompt && settings.agent === "run") {
          const transcript = join(results, `stage${stage.id}.jsonl`);
          const asked = { ...stage, prompt: substitute(stage.prompt, story.context.vars) };
          await converse(await story.agent(), asked, scenario, transcript);
        }
        for (const step of stage.after ?? []) {
          await runStep(step, story.context);
        }
      } catch (error) {
        if (error instanceof Pending) {
          // A stage after it acts on what this one left: it is pending too.
          blocked = error.message;
          record(results, stage, "pending", error.message, []);
          skip(error.message);
        }
        throw error;
      }

      const checks = await runStageChecks(
        story.context,
        stage.prompt && settings.agent === "run" ? await story.agent() : undefined,
        stage,
      );
      const transcript = join(results, `stage${stage.id}.jsonl`);
      const summary = existsSync(transcript)
        ? summarize(readFileSync(transcript, "utf8").split("\n"))
        : undefined;
      const status = statusOf(checks);
      const failed = checks.filter((check) => check.status === "fail");
      const why =
        status === "pass"
          ? `${checks.filter((check) => check.status === "pass").length} checks passed${summary ? `, picked ${summary.picked}` : ""}`
          : status === "pending"
            ? checks.map((check) => check.evidence).join("; ")
            : `${failed.map((check) => `${check.name}: ${check.evidence}`).join("; ")}${summary && !summary.ranClean ? " (the agent's turn ended in an error)" : ""}`;
      record(results, stage, status, why, checks);
      if (status === "pending") {
        skip(why);
      }
      expect(failed, why).toEqual([]);
    });
  }
});
