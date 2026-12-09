import { claudeCode } from "./claude-code.ts";
import { codex } from "./codex.ts";
import type { Runner } from "./types.ts";

const RUNNERS: Readonly<Record<string, Runner>> = { "claude-code": claudeCode, codex };

export function runnerNamed(name: string): Runner {
  const runner = RUNNERS[name];
  if (runner === undefined) {
    throw new Error(`no runner ${name}; known: ${Object.keys(RUNNERS).join(", ")}`);
  }
  return runner;
}
