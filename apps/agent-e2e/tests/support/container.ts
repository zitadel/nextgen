import { spawnSync } from "node:child_process";
import { randomBytes } from "node:crypto";
import { join } from "node:path";

import { packageRoot } from "../../src/paths.ts";
import { type AgentClient, createAgentClient } from "./agent-client.ts";
import { settings } from "./settings.ts";

const AGENT_PORT = 4000;
const READY_TIMEOUT_MS = 10 * 60 * 1000;

/** What the container needs from the host. */
export interface ContainerOptions {
  /**
   * Host directory mounted at `/ws`; the agent works in its `work` folder, so
   * the host can read what it changed.
   */
  readonly workDir: string;
  /** Host directory mounted as `/out`, where the container leaves its logs. */
  readonly outDir: string;
  /** The agent runner (container/runners): `claude-code` or `codex`. */
  readonly runner: string;
  /**
   * The project's secret, which the agent's Zitadel MCP connection carries.
   * Empty: the agent has no account and no connection (on-ramp.md §1).
   */
  readonly mcpSecret: string;
  /** Skills from the repository's `skills/` folder to install for the agent. */
  readonly skills: ReadonlyArray<string>;
}

export interface RunningAgent {
  readonly client: AgentClient;
  stop(): void;
}

const docker = (args: ReadonlyArray<string>) => {
  const result = spawnSync("docker", [...args], { encoding: "utf8" });
  return { status: result.status, stdout: result.stdout ?? "", stderr: result.stderr ?? "" };
};

const CREDENTIALS = ["ANTHROPIC_API_KEY", "CLAUDE_CODE_OAUTH_TOKEN", "OPENAI_API_KEY"] as const;

/**
 * The model credentials the runners and the simulated developer need: the env
 * file when there is one, and whichever of them the host exports.
 */
function credentialArguments(): ReadonlyArray<string> {
  const exported = CREDENTIALS.filter((name) => process.env[name] !== undefined).flatMap((name) => [
    "-e",
    name,
  ]);
  const file = settings.envFile === "" ? [] : ["--env-file", settings.envFile];
  if (file.length === 0 && exported.length === 0) {
    throw new Error(
      "No model credential. Put ANTHROPIC_API_KEY=… (and OPENAI_API_KEY=… for codex) in apps/agent-e2e/.env, " +
        "point ENV_FILE at a file that has them, or export them (mint a Claude one with `claude setup-token`).",
    );
  }
  return [...file, ...exported];
}

/**
 * Install the runner and connect it to the Zitadel MCP server, then hand over
 * to the agent server. The machine gets a git identity, as a developer's has.
 */
const bootstrap = (runner: string): string => `set -e
git config --global user.name "Developer" && git config --global user.email "dev@example.com"
git config --global --add safe.directory /ws/work
mkdir -p /ws/work && cd /ws/work
TOK="\${ANTHROPIC_API_KEY:-}"; case "$TOK" in sk-ant-oat*) export CLAUDE_CODE_OAUTH_TOKEN="$TOK"; unset ANTHROPIC_API_KEY ;; esac
node --disable-warning=ExperimentalWarning /harness/container/setup-runner.ts ${runner} >/out/runner-setup.log 2>&1
exec node --disable-warning=ExperimentalWarning /harness/container/agent-server.ts`;

const environment = (token: string, options: ContainerOptions): ReadonlyArray<string> =>
  Object.entries({
    AGENT_TOKEN: token,
    PORT: String(AGENT_PORT),
    RUNNER: options.runner,
    CALL_TIMEOUT_MS: String(settings.callTimeoutMs),
    WORK: "/ws/work",
    OUT: "/out",
    ZITADEL_MCP_URL: options.mcpSecret ? `${settings.zitadelUrlInContainer}/api/v1/mcp` : "",
    ZITADEL_MCP_SECRET: options.mcpSecret,
    ZITADEL_SKILLS: options.skills.join(","),
    IS_SANDBOX: "1",
    ZITADEL_TELEMETRY: "0",
    DO_NOT_TRACK: "1",
    DISABLE_TELEMETRY: "1",
    DISABLE_AUTOUPDATER: "1",
    DISABLE_ERROR_REPORTING: "1",
  }).flatMap(([name, value]) => ["-e", `${name}=${value}`]);

const runArguments = (options: ContainerOptions, name: string, token: string) => [
  "run",
  "-d",
  "--name",
  name,
  "-p",
  `127.0.0.1::${AGENT_PORT}`,
  // The live server runs on the host.
  "--add-host",
  "host.docker.internal:host-gateway",
  ...credentialArguments(),
  ...environment(token, options),
  "-v",
  `${options.workDir}:/ws`,
  "-v",
  `${options.outDir}:/out`,
  "-v",
  `${join(packageRoot, "container")}:/harness/container:ro`,
  "-v",
  `${join(packageRoot, "../../skills")}:/harness/skills:ro`,
  settings.image,
  "bash",
  "-lc",
  bootstrap(options.runner),
];

const sleep = (ms: number): Promise<void> => new Promise((resolve) => setTimeout(resolve, ms));

/** Wait until the agent server answers, failing with the container's own log if it dies first. */
async function untilReady(client: AgentClient, name: string, deadline: number): Promise<void> {
  if (await client.isUp()) {
    return;
  }
  if (docker(["inspect", "-f", "{{.State.Running}}", name]).stdout.trim() !== "true") {
    throw new Error(`the container exited before it was ready:\n${docker(["logs", name]).stdout}`);
  }
  if (Date.now() > deadline) {
    throw new Error(`the agent server was not ready after ${READY_TIMEOUT_MS / 1000}s`);
  }
  await sleep(2_000);
  return untilReady(client, name, deadline);
}

/**
 * Start the eval container and wait until its agent server answers. The agent
 * runs in a clean machine; its published port is bound to loopback only and
 * every call needs this run's token.
 */
export async function startAgent(options: ContainerOptions): Promise<RunningAgent> {
  const token = randomBytes(16).toString("hex");
  const name = `zitadel-story-eval-${randomBytes(4).toString("hex")}`;
  const started = docker(runArguments(options, name, token));
  if (started.status !== 0) {
    throw new Error(`docker run failed: ${started.stderr.trim()}`);
  }
  const stop = (): void => {
    docker(["rm", "-f", name]);
  };
  try {
    const published = docker(["port", name, `${AGENT_PORT}/tcp`])
      .stdout.trim()
      .split("\n")[0];
    const hostPort = published?.split(":").pop();
    if (!hostPort) {
      throw new Error(`no published port for ${name}: ${published}`);
    }
    const client = createAgentClient(`http://127.0.0.1:${hostPort}`, token);
    await untilReady(client, name, Date.now() + READY_TIMEOUT_MS);
    return { client, stop };
  } catch (error) {
    stop();
    throw error;
  }
}
