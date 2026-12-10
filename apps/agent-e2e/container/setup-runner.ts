// Runs once inside the container before the agent server: installs the
// scenario's agent CLI and connects it to the Zitadel MCP server (or not, for
// a journey without an account), then installs the skills the journey names
// from the repository's skills/ folder. The simulated developer is always
// Claude Code, so it is installed too.
import { execSync } from "node:child_process";

import { runnerNamed } from "./runners/index.ts";

const name = process.argv[2] ?? "claude-code";
const mcpUrl = process.env.ZITADEL_MCP_URL ?? "";
const runner = runnerNamed(name);
const skills = (process.env.ZITADEL_SKILLS ?? "")
  .split(",")
  .map((skill) => skill.trim())
  .filter((skill) => /^[a-z0-9-]+$/.test(skill));
const commands = [
  ...(name === "claude-code" ? [] : runnerNamed("claude-code").setup(mcpUrl).slice(0, 2)),
  ...runner.setup(mcpUrl),
  ...skills.map(
    (skill) =>
      `mkdir -p ${runner.skillsDir} && cp -r /harness/skills/${skill} ${runner.skillsDir}/`,
  ),
];
for (const command of commands) {
  console.log(`$ ${command}`);
  execSync(command, { stdio: "inherit", shell: "/bin/bash" });
}
