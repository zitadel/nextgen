import { getWorkflowMetadata } from "workflow";

/** The workflows that report how each run ended. */
export type WorkflowName =
  | "provision-billing"
  | "provision-crm"
  | "report-usage"
  | "sync-entitlements";

/**
 * The line a finished run writes, one per run: which workflow, how it ended,
 * its run id, and for a failure only the error's name. The message can carry
 * what a vendor echoed back, such as an email, so it stays in the run, which
 * `npx workflow inspect` shows. The log drain sends the line to Axiom, where
 * the Background work dashboard and the cloud-functions monitor count them.
 */
export function outcomeLine(workflow: WorkflowName, runId: string | undefined, error?: unknown) {
  return {
    event: "workflow.outcome",
    workflow,
    outcome: error === undefined ? "succeeded" : "failed",
    run_id: runId ?? null,
    ...(error === undefined ? {} : { error: error instanceof Error ? error.name : typeof error }),
  };
}

/**
 * Writes the run's outcome line, as a step so a replay of the workflow does
 * not write it again. A failure goes out at error level.
 */
export async function recordOutcome(
  workflow: WorkflowName,
  runId: string | undefined,
  error?: unknown,
): Promise<void> {
  "use step";
  const line = JSON.stringify(outcomeLine(workflow, runId, error));
  if (error === undefined) console.info(line);
  else console.error(line);
}

/**
 * Runs a workflow's steps and records how the run ended; a failure is
 * thrown on, so the run still fails. Called from a `"use workflow"` body.
 */
export async function withOutcome<T>(workflow: WorkflowName, run: () => Promise<T>): Promise<T> {
  const runId = currentRunId();
  try {
    const result = await run();
    await recordOutcome(workflow, runId);
    return result;
  } catch (error) {
    await recordOutcome(workflow, runId, error);
    throw error;
  }
}

/** The run's id inside a workflow; none when the function runs outside one, as in a test. */
function currentRunId(): string | undefined {
  try {
    return getWorkflowMetadata().workflowRunId;
  } catch {
    return undefined;
  }
}
