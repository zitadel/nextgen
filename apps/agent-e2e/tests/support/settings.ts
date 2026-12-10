import { existsSync } from "node:fs";
import { join } from "node:path";

import { packageRoot } from "../../src/paths.ts";

const env = process.env;

const secretFile = join(packageRoot, ".env");

/**
 * Everything a run can be tuned with, read once from the environment. The
 * defaults are the ones a developer wants for a normal run against a local
 * server on this checkout.
 */
export const settings = Object.freeze({
  image: env.IMAGE ?? "node:24",
  /** The live server, as the host reaches it. */
  zitadelUrl: env.ZITADEL_URL ?? "http://localhost:8080",
  /** The same server, as the container reaches it. */
  zitadelUrlInContainer: env.ZITADEL_URL_IN_CONTAINER ?? "http://host.docker.internal:8080",
  /** Where the harness runs Shop on the host for the scripted journeys. */
  shopUrl: env.SHOP_URL ?? "http://localhost:3003",
  /** A Chromium to drive Shop with, when Playwright's own download is not installed. */
  chromiumPath: env.CHROMIUM_PATH || undefined,
  envFile: env.ENV_FILE ?? (existsSync(secretFile) ? secretFile : ""),
  simModel: env.SIM_MODEL ?? "claude-haiku-5-5",
  maxTurns: env.MAX_TURNS ?? "40",
  maxQa: Number(env.MAX_QA ?? "6"),
  callTimeoutMs: Number(env.CALL_TIMEOUT_MS ?? 7 * 60 * 1000),
  /**
   * Who does a stage's job. `run` (the default) is the coding agent.
   * `skip` runs a journey's steps and checks without anyone doing the job,
   * to try the harness's wiring without tokens or a container: its stages
   * are expected to fail. `solve` runs the stage's `solve` steps instead, to
   * show its checks pass when the job is done.
   */
  agent: (env.EVAL_AGENT ?? "run") as "run" | "skip" | "solve",
  /** `STAGES=1,2` runs just those stages; a journey is stateful, so include 1. */
  stages: env.STAGES ? new Set(env.STAGES.split(",").map((id) => Number(id.trim()))) : undefined,
  outDir: env.OUT ?? join(packageRoot, "out"),
});
