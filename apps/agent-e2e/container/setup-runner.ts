// Runs once inside the container before the agent server: installs the
// scenario's agent CLI and connects it to the Zitadel MCP server. The
// simulated developer is always Claude Code, so it is installed too.
import { execSync } from "node:child_process";

import { runnerNamed } from "./runners/index.ts";

const name = process.argv[2] ?? "claude-code";
const mcpUrl = process.env.ZITADEL_MCP_URL ?? "";
const commands = [
  ...(name === "claude-code" ? [] : runnerNamed("claude-code").setup(mcpUrl).slice(0, 2)),
  ...runnerNamed(name).setup(mcpUrl),
];
for (const command of commands) {
  console.log(`$ ${command}`);
  execSync(command, { stdio: "inherit", shell: "/bin/bash" });
}
