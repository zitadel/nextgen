import type { Runner } from "./types.ts";

/**
 * OpenAI's Codex CLI (`codex exec --json`), translated into stream-json. Not
 * yet run end to end by the harness: the event names follow Codex's JSONL
 * (`thread.started`, `item.completed`, `turn.completed`); a run whose
 * transcript comes out empty means they moved, and this file is the one to fix.
 */
interface CodexEvent {
  readonly type?: string;
  readonly thread_id?: string;
  readonly usage?: Readonly<Record<string, number>>;
  readonly error?: { readonly message?: string };
  readonly item?: {
    readonly type?: string;
    readonly text?: string;
    readonly command?: string;
    readonly server?: string;
    readonly tool?: string;
    readonly arguments?: unknown;
    readonly changes?: unknown;
  };
}

const line = (value: unknown): string => JSON.stringify(value);

const assistant = (content: ReadonlyArray<Record<string, unknown>>): string =>
  line({ type: "assistant", message: { content } });

export const codex: Runner = {
  setup: (mcpUrl) => [
    { run: "npm", args: ["i", "-g", "@openai/codex@latest"] },
    // The bearer is read from the environment at call time, never written to
    // disk. A JSON string is a valid TOML basic string.
    ...(mcpUrl
      ? [
          {
            append: ".codex/config.toml",
            text: `[mcp_servers.zitadel]\nurl = ${JSON.stringify(mcpUrl)}\nbearer_token_env_var = "ZITADEL_MCP_SECRET"\n`,
          },
        ]
      : []),
  ],
  skillsDir: ".codex/skills",
  turn: (request) => ({
    file: "codex",
    args: [
      "exec",
      ...(request.sessionId ? ["resume", request.sessionId] : []),
      "--json",
      "--model",
      request.model,
      "--dangerously-bypass-approvals-and-sandbox",
      "--skip-git-repo-check",
      request.prompt,
    ],
  }),
  normalize(raw) {
    let event: CodexEvent;
    try {
      event = JSON.parse(raw) as CodexEvent;
    } catch {
      return [];
    }
    const item = event.item;
    switch (event.type) {
      case "thread.started":
        return [line({ type: "system", subtype: "init", session_id: event.thread_id })];
      case "turn.completed":
        return [line({ type: "result", is_error: false, num_turns: 1, usage: event.usage ?? {} })];
      case "turn.failed":
      case "error":
        return [
          line({ type: "result", is_error: true, num_turns: 1, error: event.error?.message }),
        ];
      case "item.completed":
        if (item?.type === "agent_message") {
          return [assistant([{ type: "text", text: item.text ?? "" }])];
        }
        if (item?.type === "command_execution") {
          return [
            assistant([{ type: "tool_use", name: "Bash", input: { command: item.command } }]),
          ];
        }
        if (item?.type === "mcp_tool_call") {
          return [
            assistant([
              {
                type: "tool_use",
                name: `mcp__${item.server}__${item.tool}`,
                input: item.arguments,
              },
            ]),
          ];
        }
        if (item?.type === "file_change") {
          return [assistant([{ type: "tool_use", name: "Edit", input: item.changes }])];
        }
        return [];
      default:
        return [];
    }
  },
};
