import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

import { parse } from "yaml";

import { packageRoot } from "./paths.ts";

export type Operation =
  | "exists"
  | "absent"
  | "eq"
  | "neq"
  | "includes"
  | "matches"
  | "count-eq"
  | "count-gte";

/**
 * A read against the live server and what its answer must look like. A read
 * is an MCP tool call (`call` with `args`), made from the host with the
 * project's secret, or a named reader the harness writes itself (`read`) for
 * what takes several calls. `${name}` in `args` and `value` is a value an
 * earlier setup step or stage stored.
 */
export interface Assertion {
  readonly name: string;
  readonly call?: string;
  readonly args?: Readonly<Record<string, unknown>>;
  readonly read?: string;
  /** Dot path into the answer; `*` maps over an array. Several paths: the first that resolves. */
  readonly path?: string | ReadonlyArray<string>;
  readonly op: Operation;
  readonly value?: unknown;
  /** Capabilities this one check needs beyond its journey's; missing ones make it pending, not failed. */
  readonly requires?: ReadonlyArray<string>;
}

/** An HTTP check the container makes against the app the agent changed. */
export interface AppCheckSpec {
  readonly check: string;
  readonly [parameter: string]: unknown;
}

/** One question a developer asks, and how its outcome is verified. */
export interface Stage {
  readonly id: number;
  readonly title: string;
  /**
   * What the developer says. It never names Zitadel: whether the agent picks
   * it is part of what is measured. A scenario with `named: true` appends
   * the journey's `naming` sentence.
   */
  readonly prompt: string;
  /** Persona for the simulated developer; a stage without one is a single agent turn. */
  readonly user?: string;
  /** Named host steps run before the agent's turn, such as `bad-delegation`. */
  readonly prepare?: ReadonlyArray<string>;
  /** Named host steps run after it and before the checks, such as `support-refunds`. */
  readonly after?: ReadonlyArray<string>;
  /**
   * Named host steps that do what the agent is asked, run in its place with
   * `EVAL_AGENT=solve`: they prove the checks pass when the job is done.
   */
  readonly solve?: ReadonlyArray<string>;
  readonly app?: AppCheckSpec;
  readonly assert?: ReadonlyArray<Assertion>;
}

/** An app that already exists: a folder under `fixtures/`, committed and installed before the journey starts. */
export interface StartingPoint {
  readonly fixture: string;
  readonly install: string;
}

export interface Journey {
  /** The journey's name: its file name, without the extension. */
  readonly name: string;
  readonly title: string;
  /** The step of the story (contracts, "The story the contracts serve") it runs. */
  readonly storyStep: number;
  /** The MVP lanes it waits for, for the report. */
  readonly lanes: ReadonlyArray<string>;
  /** Capabilities the live server must have; any missing makes every stage pending. */
  readonly requires: ReadonlyArray<string>;
  /** Named host steps that run once, before the first stage. */
  readonly setup: ReadonlyArray<string>;
  /** Origins the journey's project lists. */
  readonly origins?: ReadonlyArray<string>;
  readonly start?: StartingPoint;
  readonly stages: ReadonlyArray<Stage>;
}

const journeysDir = join(packageRoot, "journeys");

/** The names of the journeys in `journeys/`. */
export const journeyNames = (): ReadonlyArray<string> =>
  readdirSync(journeysDir)
    .filter((file) => file.endsWith(".yaml"))
    .map((file) => file.replace(/\.yaml$/, ""))
    .sort();

interface JourneyFile {
  readonly title: string;
  readonly story_step: number;
  readonly lanes?: ReadonlyArray<string>;
  readonly requires?: ReadonlyArray<string>;
  readonly setup?: ReadonlyArray<string>;
  readonly origins?: ReadonlyArray<string>;
  readonly start?: StartingPoint;
  readonly stages: ReadonlyArray<Stage>;
}

/** One journey, as `journeys/<name>.yaml` defines it. */
export function loadJourney(name: string): Journey {
  const file = parse(readFileSync(join(journeysDir, `${name}.yaml`), "utf8")) as JourneyFile;
  return {
    name,
    title: file.title,
    storyStep: file.story_step,
    lanes: file.lanes ?? [],
    requires: file.requires ?? [],
    setup: file.setup ?? [],
    ...(file.origins ? { origins: file.origins } : {}),
    ...(file.start ? { start: file.start } : {}),
    stages: file.stages,
  };
}

/** The sentence a `named` scenario adds to every prompt. */
export const NAMING = "Use Zitadel for this; its MCP server is connected as `zitadel`.";
