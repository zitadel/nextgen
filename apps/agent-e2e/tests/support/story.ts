import type { ProbeResult } from "../../src/capabilities.ts";
import type { Zitadel } from "../../src/zitadel.ts";
import type { RunningShop } from "./shop.ts";

/**
 * What a journey's steps share: the live server, the values earlier steps
 * stored (`${name}` in a journey file), and what was started for it.
 */
export interface StoryContext {
  readonly zitadel: Zitadel;
  readonly capabilities: ReadonlyMap<string, ProbeResult>;
  readonly vars: Record<string, unknown>;
  readonly origins: ReadonlyArray<string>;
  /** Folder for this run's results and screenshots. */
  readonly results: string;
  /** The host folder the coding agent works in (the container's `/ws/work`). */
  readonly workspace: string;
  shop?: RunningShop;
}

/** A step that cannot run yet because a lane has not landed: its stage is pending, not failed. */
export class Pending extends Error {
  override readonly name = "Pending";
}

/** The project's secret: the credential the harness reads the live server with. */
export function secretOf(context: StoryContext): string {
  const secret = context.vars.project_secret;
  if (typeof secret !== "string") {
    throw new Error("no project yet: the journey's setup must start with `project`");
  }
  return secret;
}

/** Call a tool on the live server and fail loudly when it refuses. */
export async function must(
  context: StoryContext,
  tool: string,
  args: Record<string, unknown> = {},
): Promise<unknown> {
  const answer = await context.zitadel.call(secretOf(context), tool, args);
  if (!answer.ok) {
    throw new Error(`${tool} refused: ${answer.text.slice(0, 500)}`);
  }
  return answer.json;
}

export const needs = (context: StoryContext, ...capabilities: ReadonlyArray<string>): void => {
  const lacking = capabilities
    .map((name) => context.capabilities.get(name))
    .filter((found): found is ProbeResult => found !== undefined && !found.present);
  if (lacking.length > 0) {
    throw new Pending(
      `pending: ${lacking.map((found) => `${found.name} (${found.lane} lane: ${found.evidence})`).join("; ")}`,
    );
  }
};

/** A host step, with the text after `:` in its name as its argument (`shop-application:no-rules`). */
export type Step = (context: StoryContext, argument: string) => Promise<void>;

/** The live login config's version. */
export async function liveVersion(context: StoryContext): Promise<string> {
  return String(((await must(context, "getLoginConfig")) as { version?: string }).version ?? "");
}

/** Apply a change to the login config on top of what is live; answers the new version. */
export async function apply(
  context: StoryContext,
  set: Record<string, unknown>,
  message: string,
): Promise<string> {
  await must(context, "applyLoginConfig", {
    body: { expected_version: await liveVersion(context), message, set },
  });
  return liveVersion(context);
}
