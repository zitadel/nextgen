// Runs once inside the container before the agent server: installs the
// scenario's agent CLI and connects it to the Zitadel MCP server (or not, for
// a journey without an account), then installs the skills the journey names
// from the repository's skills/ folder. The simulated developer is always
// Claude Code, so it is installed too. No step goes through a shell: each is a
// program with its arguments, or text appended to a file.
import { execFileSync } from "node:child_process";
import { appendFileSync, cpSync, mkdirSync } from "node:fs";
import { homedir } from "node:os";
import { dirname, join } from "node:path";

import { runnerNamed } from "./runners/index.ts";
import type { SetupStep } from "./runners/types.ts";

/** The MCP URL from the host, or "" for none; anything but an http(s) URL stops the setup. */
export function checkedMcpUrl(value: string): string {
  if (value === "") {
    return "";
  }
  const url = new URL(value);
  if (url.protocol !== "http:" && url.protocol !== "https:") {
    throw new Error(`ZITADEL_MCP_URL must be an http or https URL, not ${url.protocol}`);
  }
  return url.href;
}

/** The skill names the host asked for, each a plain folder name. */
export function skillNames(value: string): ReadonlyArray<string> {
  return value
    .split(",")
    .map((skill) => skill.trim())
    .filter((skill) => /^[a-z0-9-]+$/.test(skill));
}

function shown(step: SetupStep): string {
  if ("append" in step) {
    return `append to ~/${step.append}`;
  }
  const args = step.args.map((arg, index) => (step.secretArgs?.includes(index) ? "***" : arg));
  return [step.run, ...args].join(" ");
}

function perform(step: SetupStep): void {
  console.log(`$ ${shown(step)}`);
  if ("append" in step) {
    const path = join(homedir(), step.append);
    mkdirSync(dirname(path), { recursive: true });
    appendFileSync(path, step.text);
    return;
  }
  try {
    execFileSync(step.run, [...step.args], { stdio: "inherit" });
  } catch (error) {
    if (!step.optional) {
      throw error;
    }
    console.log(`(optional step failed: ${(error as Error).message})`);
  }
}

function main(): void {
  const name = process.argv[2] ?? "claude-code";
  const mcpUrl = checkedMcpUrl(process.env.ZITADEL_MCP_URL ?? "");
  const secret = process.env.ZITADEL_MCP_SECRET ?? "";
  const runner = runnerNamed(name);
  const steps = [
    ...(name === "claude-code" ? [] : runnerNamed("claude-code").setup("", "")),
    ...runner.setup(mcpUrl, secret),
  ];
  for (const step of steps) {
    perform(step);
  }
  for (const skill of skillNames(process.env.ZITADEL_SKILLS ?? "")) {
    const target = join(homedir(), runner.skillsDir, skill);
    console.log(`$ copy skill ${skill} to ~/${runner.skillsDir}`);
    cpSync(join("/harness/skills", skill), target, { recursive: true });
  }
}

if (import.meta.main) {
  main();
}
