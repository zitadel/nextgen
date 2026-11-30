import { Flags } from "@oclif/core";
import { z } from "zod";

import { ChangeCommand } from "@/cli/commands/bases";
import { CommandGroups } from "@/cli/commands/groups";
import type { Admitted, CommandResult } from "@/cli/core";
import { reads, type Refused } from "@/cli/core/flags";
import { type Refusal, refusalError } from "@/cli/core/refusal";
import { Telemetered } from "@/cli/telemetry/telemetered";
import { Mcp as McpServer } from "@/lib/mcp";
import { prose } from "@/lib/oclif/rendering";
import { Output } from "@/lib/ui";

/** The environment whose project an agent may change. */
const DEVELOPMENT = "development";

/**
 * A part of the API to narrow the tools to, as `api ls` names it, in any case.
 * It refuses a name no tool carries, so a typo does not serve an empty list.
 */
const TAG = {
  schema: z.string().refine(
    (tag) => {
      return McpServer.tags().some((known) => {
        return known.toLowerCase() === tag.toLowerCase();
      });
    },
    { error: "no tool belongs to it" },
  ),
  refusal: {
    message: "{value} is no part of the API that has tools",
    hint: "The parts: {tags}.",
  },
  values: {
    tags: McpServer.tags().join(", "),
  },
} as const satisfies Refused<string>;

/**
 * How JSON mode is refused: stdout carries the protocol and nothing else, so
 * there is no envelope to print.
 */
const JSON_REFUSAL = {
  message:
    "The mcp command writes only the Model Context Protocol to stdout, so it has no JSON envelope",
  hint: "Leave out --json and unset ZITADEL_CONTENT_TYPE.",
} as const satisfies Refusal;

/** How a run at a terminal is refused: the command talks to an MCP client, not to a person. */
const TERMINAL_REFUSAL = {
  message: "The mcp command serves an MCP client on stdin and stdout, and this is a terminal",
  hint: "Add the command to your MCP client as a stdio server, and let the client start it.",
} as const satisfies Refusal;

/**
 * How writes are refused outside development: the project secret is the whole
 * project and names no person, so an agent changes only the project a
 * developer builds against.
 */
const WRITES_OFF_DEVELOPMENT_REFUSAL = {
  message: "--allow-writes serves the development environment only, and this is {environment}",
  hint: "Leave out --allow-writes to read {environment}, or add --dry-run to see what a call would send.",
} as const satisfies Refusal;

/**
 * `zitadel mcp` — the Zitadel API as MCP tools, served on stdio to the agent
 * that starts it: one tool per operation an operator calls, with the server
 * and project secret every other command uses (ADR 091).
 *
 * The tools only read unless `--allow-writes`, which serves the development
 * environment alone. A tool that deletes, revokes or rolls back asks the
 * person through the client first. An operation that returns a credential is
 * never a tool, so no secret enters the agent's context.
 *
 * stdout carries the protocol and nothing else, so the command prints no
 * envelope and draws nothing while it serves.
 */
export default class Mcp extends Telemetered(ChangeCommand) {
  static override description =
    "Serve the Zitadel API to an AI agent as MCP tools.\n\nAn MCP client starts the command as a stdio server, which calls the API with this project's server and project secret. Each tool is one operation, named by its operationId and typed by its schema. The tools only read unless --allow-writes, which serves the development environment only; a tool that deletes, revokes or rolls back asks the person at the client first. With --dry-run, a call that writes answers with its request instead of sending it.\n\nExperimental: its tools and flags may change.";
  static override group = CommandGroups.apiAndEvents;
  static override groupOrder = 3;

  static override examples = [
    "<%= config.bin %> mcp",
    "<%= config.bin %> mcp --tag Users --tag Teams",
    "<%= config.bin %> mcp --allow-writes",
    "<%= config.bin %> mcp --allow-writes --dry-run",
  ];
  static override flags = {
    "allow-writes": Flags.boolean({
      description:
        "Also offer the operations that create, change or delete. Development environment only.",
    }),
    tag: Flags.custom<string>({
      parse: reads(TAG),
    })({
      description:
        "Only the operations of this part of the API (Users, Teams, …), as the api ls command lists them. Repeatable.",
      multiple: true,
    }),
  };

  /**
   * Serves the tools, answering a call that writes with the request it would
   * send.
   *
   * @param input - The flags the command accepts.
   * @returns What the session did.
   */
  protected async preview({ flags }: Admitted<typeof Mcp>): Promise<CommandResult> {
    return this.served(flags);
  }

  /**
   * Serves the tools.
   *
   * @param input - The flags the command accepts.
   * @returns What the session did.
   */
  protected async apply({ flags }: Admitted<typeof Mcp>): Promise<CommandResult> {
    return this.served(flags);
  }

  /**
   * Serves one session on the process's stdin and stdout until the client
   * closes its end. Everything is refused before the first byte of protocol,
   * so a refusal reaches the person who configured the client as an error and
   * never as a half-open session.
   *
   * @param flags - The run's `--allow-writes` and `--tag`.
   * @returns What the session did, drawn nowhere: stdout held the protocol.
   * @throws {ZitadelError} In JSON mode, at a terminal, or offering writes outside development.
   */
  private async served(flags: Admitted<typeof Mcp>["flags"]): Promise<CommandResult> {
    if (Output.json) {
      throw refusalError(JSON_REFUSAL, {});
    }
    if (this.isTTY) {
      throw refusalError(TERMINAL_REFUSAL, {});
    }
    const environment = this.environment.name.value;
    if (flags.allowWrites && !this.dryRun && environment !== DEVELOPMENT) {
      throw refusalError(WRITES_OFF_DEVELOPMENT_REFUSAL, { environment });
    }
    const { client, projectId, server } = await this.connect();

    const { tools, calls } = await McpServer.offering({
      writes: flags.allowWrites,
      tags: flags.tag ?? [],
    }).serve(
      {
        version: this.meta.cliVersion,
        server,
        projectId,
        client,
        dryRun: this.dryRun,
      },
      {
        stdin: process.stdin,
        stdout: process.stdout,
        signal: this.signal,
      },
    );
    const title = this.dryRun
      ? "Served the Zitadel API over MCP (dry run)"
      : "Served the Zitadel API over MCP";

    return {
      status: "ok",
      data: {
        title,
        ...(this.dryRun ? { dry_run: true } : {}),
        tools,
        calls,
      },
      pretty: prose(""),
      summary: {
        title,
        sections: [],
      },
    };
  }
}
