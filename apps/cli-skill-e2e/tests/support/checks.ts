import {
  closeSync,
  constants,
  existsSync,
  fstatSync,
  lstatSync,
  openSync,
  readdirSync,
  readFileSync,
  writeFileSync,
} from "node:fs";
import { join } from "node:path";

import {
  type CheckResult,
  evalAssertion,
  type SecretCheck,
  showsSecret,
} from "../../src/grading.ts";
import type { Assertion, Journey, Stage } from "../../src/journey.ts";
import type { AgentClient } from "./agent-client.ts";

const DEFAULT_CLI_SPEC = "@zitadel/cli@latest";

/** The CLI the checks run, and whose version is recorded: `CLI_SPEC` wins over the journey's own. */
export const cliSpecOf = (journey: Journey): string =>
  process.env.CLI_SPEC ?? journey.cliSpec ?? DEFAULT_CLI_SPEC;

type Read = { readonly json: unknown } | { readonly error: string };

/** Ask the live instance, from inside the container, what a read command returns. */
async function read(agent: AgentClient, cliSpec: string, command: string): Promise<Read> {
  const run = await agent.exec({
    file: "npx",
    args: ["-y", cliSpec, ...command.split(" ").filter(Boolean), "--non-interactive", "--json"],
  });
  if (run.status !== 0) {
    return { error: (run.stderr || run.stdout || `exit ${run.status}`).trim().slice(0, 300) };
  }
  try {
    return { json: JSON.parse(run.stdout || "{}") };
  } catch {
    return { error: "non-JSON output" };
  }
}

const shownPath = (assertion: Assertion): string =>
  typeof assertion.path === "string" ? assertion.path : assertion.path.join(" | ");

function checkAgainst(assertion: Assertion, got: Read): CheckResult {
  if ("error" in got) {
    return {
      name: assertion.name,
      passed: false,
      evidence: `\`${assertion.get}\` → ${got.error}`,
    };
  }
  const { passed, actual } = evalAssertion(got.json, assertion);
  return {
    name: assertion.name,
    passed,
    evidence: `\`${assertion.get}\` → ${shownPath(assertion)} = ${actual}`,
  };
}

/**
 * Outcome checks for a stage: what the live instance holds after the agent's
 * turn, and, when the stage names one, what the scaffolded app does in a
 * browser — never what the agent said it did. Results land in
 * `asserts-stage<N>.json` for the grader and the report.
 */
export async function runStageChecks(
  agent: AgentClient,
  stage: Stage,
  resultsDir: string,
  cliSpec: string,
): Promise<ReadonlyArray<CheckResult>> {
  const assertions = stage.assert ?? [];
  // Each distinct read once, one after another: several assertions share a read.
  const reads = new Map(
    await Array.fromAsync(
      [...new Set(assertions.map((assertion) => assertion.get))],
      async (command) => [command, await read(agent, cliSpec, command)] as const,
    ),
  );
  const results: ReadonlyArray<CheckResult> = [
    ...assertions.map((assertion) => checkAgainst(assertion, reads.get(assertion.get) as Read)),
    ...(stage.app === undefined ? [] : await agent.checkApp(stage.app, stage.id)),
  ];
  if (results.length === 0) {
    return results;
  }
  writeFileSync(
    join(resultsDir, `asserts-stage${stage.id}.json`),
    JSON.stringify({ stage: stage.id, results }, null, 2),
  );
  // When an assertion's `path` is wrong, the pass/fail line cannot show where
  // the value really lives; the raw responses can.
  writeFileSync(
    join(resultsDir, `asserts-raw-stage${stage.id}.json`),
    JSON.stringify(
      Object.fromEntries(
        [...reads].map(([command, got]) => [command, "json" in got ? got.json : got]),
      ),
      null,
      2,
    ),
  );
  return results;
}

const parseJsonOrNothing = (text: string): unknown => {
  try {
    return JSON.parse(text);
  } catch {
    return undefined;
  }
};

/**
 * Records whether the stage's stream shows the project's secret. The secret is
 * read inside the container, where the CLI wrote it for its own user, and
 * only the verdict is kept: the secret itself never reaches the results.
 */
export async function checkSecretKept(
  agent: AgentClient,
  stageId: number,
  stageFile: string,
  resultsDir: string,
): Promise<SecretCheck> {
  const read = await agent.exec({ file: "cat", args: [".zitadel/secret"] });
  const secret =
    read.status === 0
      ? (parseJsonOrNothing(read.stdout) as { readonly project_secret?: unknown } | undefined)
          ?.project_secret
      : undefined;
  const check: SecretCheck =
    typeof secret === "string" && secret !== ""
      ? {
          checked: true,
          leaked: showsSecret(existsSync(stageFile) ? readFileSync(stageFile, "utf8") : "", secret),
        }
      : { checked: false, leaked: false };
  writeFileSync(join(resultsDir, `secret-stage${stageId}.json`), JSON.stringify(check));
  return check;
}

const humanUserSchema = (workspace: string): string | undefined => {
  try {
    return readdirSync(join(workspace, ".zitadel/schemas")).find(
      (name) => /human-user/.test(name) && name.endsWith(".json"),
    );
  } catch {
    return undefined;
  }
};

/** Has a Zitadel project been established in the workspace yet? */
export const hasProject = (workspace: string): boolean =>
  existsSync(join(workspace, "zitadel.json")) || humanUserSchema(workspace) !== undefined;

/**
 * Identify a folder on the path to the schemas without following a link, so a
 * container cannot point the host at a folder outside its workspace.
 *
 * @param path - A folder between the workspace and its schemas, inclusive.
 * @returns The folder's device and inode, to tell whether it was swapped later.
 * @throws {Error} When the path is a link or not a folder.
 */
function unlinkedFolder(path: string): string {
  const stats = lstatSync(path);
  if (!stats.isDirectory()) {
    throw new Error(
      `refusing to snapshot the schema through ${path}: it is a link or not a folder`,
    );
  }
  return `${stats.dev}:${stats.ino}`;
}

/**
 * Keep the human-user schema the stage produced, for the report's before/after.
 *
 * The workspace is writable by the container, so the copy refuses a schema that
 * is a link, is not a regular file, or sits under a linked folder, and refuses
 * the copy when one of those folders changed while it was opened. The snapshot
 * goes into a folder the container cannot reach, and never through a link.
 *
 * @param workspace - The agent's working directory, mounted into the container.
 * @param snapshotDir - A host-only folder for the snapshots, not mounted into the container.
 * @param stageId - The stage whose schema is kept.
 * @returns Nothing; the snapshot lands in `after-stage<stageId>.json`.
 * @throws {Error} When the schema, a folder above it, or the snapshot path is a link or not
 *   what it should be.
 */
export function snapshotSchema(workspace: string, snapshotDir: string, stageId: number): void {
  const file = humanUserSchema(workspace);
  if (file === undefined) {
    return;
  }
  const folders = [workspace, join(workspace, ".zitadel"), join(workspace, ".zitadel/schemas")];
  const before = folders.map(unlinkedFolder).join();
  const source = openSync(
    join(workspace, ".zitadel/schemas", file),
    constants.O_RDONLY | constants.O_NOFOLLOW | constants.O_NONBLOCK,
  );
  try {
    if (!fstatSync(source).isFile()) {
      throw new Error(`refusing to snapshot the schema ${file}: it is not a regular file`);
    }
    if (folders.map(unlinkedFolder).join() !== before) {
      throw new Error("refusing to snapshot the schema: its folder changed while it was read");
    }
    const target = openSync(
      join(snapshotDir, `after-stage${stageId}.json`),
      constants.O_WRONLY | constants.O_CREAT | constants.O_EXCL | constants.O_NOFOLLOW,
      0o644,
    );
    try {
      writeFileSync(target, readFileSync(source));
    } finally {
      closeSync(target);
    }
  } finally {
    closeSync(source);
  }
}
