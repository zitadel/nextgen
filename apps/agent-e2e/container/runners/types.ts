/** One agent turn the host asked for. */
export interface TurnRequest {
  readonly prompt: string;
  readonly model: string;
  readonly maxTurns: string | number;
  readonly sessionId?: string | null;
}

/**
 * One setup step, run without a shell: a program with its arguments, or text
 * appended to a file under the home folder. Nothing in a step is parsed by a
 * shell, so a value such as the MCP URL can never become a command.
 */
export type SetupStep =
  | {
      readonly run: string;
      readonly args: ReadonlyArray<string>;
      /** A step whose failure the setup carries on after. */
      readonly optional?: boolean;
      /** Arguments that hold a secret, shown masked in the log. */
      readonly secretArgs?: ReadonlyArray<number>;
    }
  | { readonly append: string; readonly text: string };

/**
 * A coding agent the harness can drive. The eval is model-neutral: a runner
 * says how to install its CLI, connect it to the Zitadel MCP server, start a
 * turn, and how to read its output as Claude Code stream-json lines, which is
 * the one shape the host reads (src/transcript.ts).
 */
export interface Runner {
  /**
   * Steps run once in the container: install the CLI and connect Zitadel's
   * MCP server with the bearer `secret`. An empty `mcpUrl` means the agent
   * has no Zitadel account yet: install the CLI and connect nothing. The
   * caller has checked that a non-empty `mcpUrl` is an http(s) URL.
   */
  setup(mcpUrl: string, secret: string): ReadonlyArray<SetupStep>;
  /** Where the CLI finds skills (`<dir>/<name>/SKILL.md`) under the home folder, for a journey that installs some. */
  readonly skillsDir: string;
  /** The command for one turn, run in the workspace. */
  turn(request: TurnRequest): { readonly file: string; readonly args: ReadonlyArray<string> };
  /** One line the CLI printed, as zero or more stream-json lines. */
  normalize(line: string): ReadonlyArray<string>;
}
