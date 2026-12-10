/** One agent turn the host asked for. */
export interface TurnRequest {
  readonly prompt: string;
  readonly model: string;
  readonly maxTurns: string | number;
  readonly sessionId?: string | null;
}

/**
 * A coding agent the harness can drive. The eval is model-neutral: a runner
 * says how to install its CLI, connect it to the Zitadel MCP server, start a
 * turn, and how to read its output as Claude Code stream-json lines, which is
 * the one shape the host reads (src/transcript.ts).
 */
export interface Runner {
  /**
   * Shell commands, run once in the container: install the CLI and connect
   * Zitadel's MCP server. An empty `mcpUrl` means the agent has no Zitadel
   * account yet: install the CLI and connect nothing.
   */
  setup(mcpUrl: string): ReadonlyArray<string>;
  /** Where the CLI finds skills (`<dir>/<name>/SKILL.md`), for a journey that installs some. */
  readonly skillsDir: string;
  /** The command for one turn, run in the workspace. */
  turn(request: TurnRequest): { readonly file: string; readonly args: ReadonlyArray<string> };
  /** One line the CLI printed, as zero or more stream-json lines. */
  normalize(line: string): ReadonlyArray<string>;
}
