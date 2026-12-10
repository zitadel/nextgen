import type { Runner } from "./types.ts";

/**
 * Claude Code in print mode. Its stream-json is the harness's own shape, so
 * lines pass through. The MCP server is added at user scope with the
 * project's secret as a bearer header, as a developer would add it, unless
 * the journey starts without an account.
 */
/** Runs the package's own installer for the native binary, found under `npm root -g`. */
const INSTALL_NATIVE = [
  'const { execFileSync } = require("node:child_process");',
  'const root = execFileSync("npm", ["root", "-g"], { encoding: "utf8" }).trim();',
  "require(`${root}/@anthropic-ai/claude-code/install.cjs`);",
].join(" ");

export const claudeCode: Runner = {
  setup: (mcpUrl, secret) => [
    { run: "npm", args: ["i", "-g", "@anthropic-ai/claude-code@latest"] },
    {
      run: "node",
      args: ["-e", INSTALL_NATIVE],
      optional: true,
    },
    ...(mcpUrl
      ? [
          {
            run: "claude",
            args: [
              "mcp",
              "add",
              "--scope",
              "user",
              "--transport",
              "http",
              "zitadel",
              mcpUrl,
              "--header",
              `Authorization: Bearer ${secret}`,
            ],
            secretArgs: [9],
          },
        ]
      : []),
  ],
  skillsDir: ".claude/skills",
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
