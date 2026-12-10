import type { Runner } from "./types.ts";

/**
 * Claude Code in print mode. Its stream-json is the harness's own shape, so
 * lines pass through. The MCP server is added at user scope with the
 * project's secret as a bearer header, as a developer would add it, unless
 * the journey starts without an account.
 */
export const claudeCode: Runner = {
  setup: (mcpUrl) => [
    "npm i -g @anthropic-ai/claude-code@latest",
    'node "$(npm root -g)/@anthropic-ai/claude-code/install.cjs" || true',
    ...(mcpUrl
      ? [
          `claude mcp add --scope user --transport http zitadel '${mcpUrl}' --header "Authorization: Bearer $ZITADEL_MCP_SECRET"`,
        ]
      : []),
  ],
  skillsDir: "~/.claude/skills",
  turn: (request) => ({
    file: "claude",
    args: [
      "-p",
      request.prompt,
      "--model",
      request.model,
      "--output-format",
      "stream-json",
      "--verbose",
      "--dangerously-skip-permissions",
      "--max-turns",
      String(request.maxTurns),
      ...(request.sessionId ? ["--resume", request.sessionId] : []),
    ],
  }),
  normalize: (line) => [line],
};
