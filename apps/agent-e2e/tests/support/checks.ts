import { writeFileSync } from "node:fs";
import { join } from "node:path";

import { type CheckResult, evalAssertion, substitute } from "../../src/assert.ts";
import { missing, pendingReason } from "../../src/capabilities.ts";
import type { Assertion, Stage } from "../../src/journey.ts";
import type { AgentClient } from "./agent-client.ts";
import { ignoredByGit, secretInWorkspace } from "./on-ramp-steps.ts";
import { type StoryContext, secretOf } from "./story.ts";

type Read = { readonly json: unknown } | { readonly error: string };

type Reader = (context: StoryContext) => Promise<unknown>;

const tool = async (
  context: StoryContext,
  name: string,
  args: Record<string, unknown> = {},
): Promise<unknown> => {
  const answer = await context.zitadel.call(secretOf(context), name, args);
  if (!answer.ok) {
    throw new Error(`${name}: ${answer.text.slice(0, 300)}`);
  }
  return answer.json;
};

/** Every application of the live login config, each as its revision holds it. */
async function liveApplications(context: StoryContext): Promise<unknown[]> {
  const config = (await tool(context, "getLoginConfig")) as {
    resources?: Array<{ kind: string; revision_id: string }>;
  };
  const revisions = (config.resources ?? []).filter((resource) => resource.kind === "application");
  return Promise.all(
    revisions.map((resource) =>
      tool(context, "getApplicationRevision", { revision_id: resource.revision_id }),
    ),
  );
}

/** Reads that take more than one call, named in a journey's `read`. */
const READERS: Readonly<Record<string, Reader>> = {
  /** What the journey's steps stored, such as the support agent's answers. */
  async vars(context) {
    return context.vars;
  },

  /** The connection of the team whose name holds "acme" (contracts §10). */
  async "acme-connection"(context) {
    const teams = (await tool(context, "queryTeams", { body: {} })) as {
      teams?: Array<{ id: string; name: string }>;
      items?: Array<{ id: string; name: string }>;
    };
    const acme = (teams.teams ?? teams.items ?? []).find((team) => /acme/i.test(team.name));
    if (acme === undefined) {
      throw new Error("no team whose name holds Acme");
    }
    return tool(context, "getTeamConnection", { team_id: acme.id });
  },

  /**
   * Each confidential client of the live applications: whether its secret is
   * a `${{ VAR }}` reference, and whether that variable is set as a secret.
   * A release names a secret, never holds it (contracts §1).
   */
  async "client-secrets"(context) {
    const applications = (await liveApplications(context)) as Array<{
      definition?: {
        clients?: Array<{ slug?: string; type?: string; secret?: unknown }>;
      };
    }>;
    const variables = ((await tool(context, "listVariables")) ?? {}) as Record<
      string,
      { primary?: { secret?: boolean } }
    >;
    return applications.flatMap((application) =>
      (application.definition?.clients ?? [])
        .filter((client) => client.type === "confidential")
        .map((client) => {
          const reference =
            typeof client.secret === "string"
              ? /^\$\{\{\s*([A-Za-z0-9_]+)\s*\}\}$/.exec(client.secret)?.[1]
              : undefined;
          return {
            slug: client.slug,
            from_variable: reference !== undefined,
            variable_set: reference !== undefined && variables[reference]?.primary?.secret === true,
          };
        }),
    );
  },

  /** Every flow definition of the live login config, each as its revision holds it. */
  async flows(context) {
    const config = (await tool(context, "getLoginConfig")) as {
      resources?: Array<{ kind: string; revision_id: string }>;
    };
    const revisions = (config.resources ?? []).filter(
      (resource) => resource.kind === "flow_definition",
    );
    return Promise.all(
      revisions.map((resource) =>
        tool(context, "getFlowDefinition", { flow_definition_id: resource.revision_id }),
      ),
    );
  },

  applications: liveApplications,

  /**
   * Where the app keeps the project secret (on-ramp §1): in an env file of the
   * workspace that git ignores, never in a committed file.
   */
  async "workspace-env"(context) {
    const found = secretInWorkspace(context.workspace);
    return {
      secret_in_env: found !== undefined,
      file: found?.file,
      env_ignored: found !== undefined && ignoredByGit(context.workspace, found.file),
    };
  },
};

export const readerNames = (): ReadonlyArray<string> => Object.keys(READERS);

async function read(context: StoryContext, assertion: Assertion): Promise<Read> {
  try {
    if (assertion.read !== undefined) {
      const reader = READERS[assertion.read];
      if (reader === undefined) {
        return { error: `no reader ${assertion.read}` };
      }
      return { json: await reader(context) };
    }
    if (assertion.call !== undefined) {
      return {
        json: await tool(context, assertion.call, substitute({ ...assertion.args }, context.vars)),
      };
    }
    return { error: "an assertion needs `call` or `read`" };
  } catch (error) {
    return { error: error instanceof Error ? error.message : String(error) };
  }
}

const source = (assertion: Assertion): string =>
  assertion.read !== undefined
    ? `read ${assertion.read}`
    : `${assertion.call}(${JSON.stringify(assertion.args ?? {})})`;

async function check(context: StoryContext, assertion: Assertion): Promise<CheckResult> {
  const lacking = missing(context.capabilities, assertion.requires ?? []);
  if (lacking.length > 0) {
    return { name: assertion.name, status: "pending", evidence: pendingReason(lacking) };
  }
  const got = await read(context, assertion);
  if ("error" in got) {
    return {
      name: assertion.name,
      status: "fail",
      evidence: `${source(assertion)} → ${got.error}`,
    };
  }
  const { passed, actual } = evalAssertion(got.json, substitute(assertion, context.vars));
  const path = assertion.path === undefined ? "" : ` ${[assertion.path].flat().join(" | ")} =`;
  return {
    name: assertion.name,
    status: passed ? "pass" : "fail",
    evidence: `${source(assertion)} →${path} ${actual}`,
  };
}

/**
 * A stage's outcome on the live server, and in the app the agent changed when
 * the stage names an app check: never what the agent said it did. The
 * results land in `checks-stage<N>.json`.
 */
export async function runStageChecks(
  context: StoryContext,
  agent: AgentClient | undefined,
  stage: Stage,
): Promise<ReadonlyArray<CheckResult>> {
  const results: ReadonlyArray<CheckResult> = [
    ...(await Array.fromAsync(stage.assert ?? [], (assertion) => check(context, assertion))),
    ...(stage.app === undefined || agent === undefined ? [] : await agent.checkApp(stage.app)),
  ];
  writeFileSync(
    join(context.results, `checks-stage${stage.id}.json`),
    JSON.stringify(results, null, 2),
  );
  return results;
}
