import { mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { inject, test as base } from "vitest";

import {
  missing,
  type ProbeResult,
  pendingReason,
  probeCapabilities,
} from "../src/capabilities.ts";
import { type Journey, loadJourney } from "../src/journey.ts";
import { createZitadel } from "../src/zitadel.ts";
import type { Scenario } from "../scenarios.ts";
import type { AgentClient } from "./support/agent-client.ts";
import { startAgent } from "./support/container.ts";
import { seedWorkspace } from "./support/seed.ts";
import { settings } from "./support/settings.ts";
import { runStep } from "./support/steps.ts";
import { Pending, type StoryContext } from "./support/story.ts";

declare module "vitest" {
  export interface ProvidedContext {
    scenario: Scenario;
    repeat: number;
    journey: string;
  }
}

/** The journey's world: the live server's state for it, and why it is pending when it is. */
export interface Story {
  readonly context: StoryContext;
  /** Set when a capability or a setup step the whole journey needs is missing. */
  readonly pending: string | undefined;
  /** The coding agent's container, started on first use: a pending journey never starts one. */
  agent(): Promise<AgentClient>;
}

/**
 * `test` with the fixtures a journey needs, all alive for the whole file:
 * a journey is one stateful story, each stage building on the last.
 */
export const test = base.extend<{
  scenario: Scenario;
  repeat: number;
  journey: Journey;
  dir: string;
  workspace: string;
  results: string;
  capabilities: ReadonlyMap<string, ProbeResult>;
  story: Story;
}>({
  scenario: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest requires a destructured first argument.
    async ({}, use) => use(inject("scenario")),
    { scope: "file" },
  ],
  repeat: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest requires a destructured first argument.
    async ({}, use) => use(inject("repeat")),
    { scope: "file" },
  ],
  journey: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest requires a destructured first argument.
    async ({}, use) => use(loadJourney(inject("journey"))),
    { scope: "file" },
  ],
  dir: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest requires a destructured first argument.
    async ({}, use) => {
      const dir = await mkdtemp(join(tmpdir(), "zitadel-story-"));
      await use(dir);
      await rm(dir, { recursive: true, force: true }).catch(() => undefined);
    },
    { scope: "file" },
  ],
  workspace: [
    async ({ dir }, use) => {
      const workspace = join(dir, "work");
      await mkdir(workspace);
      await use(workspace);
    },
    { scope: "file" },
  ],
  results: [
    async ({ scenario, repeat, journey }, use) => {
      const dir = join(settings.outDir, journey.name, scenario.name, `r${repeat}`);
      await rm(dir, { recursive: true, force: true });
      await mkdir(dir, { recursive: true });
      await writeFile(
        join(dir, "run.json"),
        JSON.stringify(
          { scenario, repeat, journey: journey.name, startedAt: new Date().toISOString() },
          null,
          2,
        ),
      );
      await use(dir);
    },
    { scope: "file" },
  ],
  capabilities: [
    async ({ results }, use) => {
      const probed = await probeCapabilities(createZitadel(settings.zitadelUrl));
      await writeFile(
        join(results, "capabilities.json"),
        JSON.stringify([...probed.values()], null, 2),
      );
      await use(probed);
    },
    { scope: "file" },
  ],
  story: [
    async ({ scenario, journey, dir, workspace, results, capabilities }, use) => {
      const context: StoryContext = {
        zitadel: createZitadel(settings.zitadelUrl),
        capabilities,
        vars: {},
        origins: journey.origins ?? ["http://localhost:3000"],
        results,
        workspace,
      };
      let pending: string | undefined;
      const lacking = missing(capabilities, journey.requires);
      if (lacking.length > 0) {
        pending = pendingReason(lacking);
      } else {
        try {
          for (const step of journey.setup) {
            await runStep(step, context);
          }
        } catch (error) {
          if (!(error instanceof Pending)) {
            await context.shop?.stop();
            throw error;
          }
          pending = error.message;
        }
      }
      let running: Awaited<ReturnType<typeof startAgent>> | undefined;
      const story: Story = {
        context,
        pending,
        async agent() {
          if (running === undefined) {
            running = await startAgent({
              workDir: dir,
              outDir: results,
              runner: scenario.runner,
              // An agent without an account starts with no connection, even
              // once the harness knows a project from an earlier step.
              mcpSecret:
                journey.zitadel === "project" ? String(context.vars.project_secret ?? "") : "",
              skills: journey.zitadel === "none" ? ["zitadel"] : [],
            });
            if (journey.start !== undefined) {
              await seedWorkspace(running.client, workspace, journey.start);
            }
          }
          return running.client;
        },
      };
      try {
        await use(story);
      } finally {
        running?.stop();
        await context.shop?.stop();
      }
    },
    { scope: "file" },
  ],
});
