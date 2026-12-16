import { ReadCommand } from "@/cli/commands/bases";
import { CommandGroups } from "@/cli/commands/groups";
import type { CommandResult } from "@/cli/core";
import { Telemetered } from "@/cli/telemetry/telemetered";
import { escapeControlCharacters } from "@/lib/terminal-text";

/**
 * The `logins list` command: the project's Logins: the flows each names, the
 * applications that use it, and whether something saved since waits for it.
 */
export default class LoginsList extends Telemetered(ReadCommand) {
  static override description = "List the project's Logins and what waits for each.";
  // Listed only for a project in the pinned_logins mode, by the integrity-mode hook.
  static override hidden = true;
  static override group = CommandGroups.projectSettings;
  static override groupOrder = 8;

  static override examples = ["<%= config.bin %> logins list"];

  /**
   * Lists the project's Logins.
   *
   * @returns The Logins.
   */
  protected async execute(): Promise<CommandResult> {
    const { client, projectId } = await this.connect();
    const { logins } = await client.listLogins(projectId, { limit: 100 });
    const state = (login: (typeof logins)[number]): string => {
      if (login.version === "") {
        return "never updated";
      }
      if (login.updates.length === 0) {
        return "up to date";
      }

      return `${login.updates.length} to update, ${login.ready ? "ready" : "not ready"}`;
    };
    const table = await this.tabulate(
      ["login", "flows", "applications", "state"],
      logins.map((login) => {
        return {
          login: escapeControlCharacters(login.slug),
          flows: escapeControlCharacters(login.flows.join(", ")),
          applications: escapeControlCharacters(
            login.applications
              .map((application) => {
                return application.slug;
              })
              .join(", "),
          ),
          state: state(login),
        };
      }),
    );
    const title = logins.length === 0 ? "No Logins" : `${logins.length} Logins`;

    return {
      status: "ok",
      data: { title, logins },
      summary: { title, sections: [], lines: logins.length === 0 ? [] : table.split("\n") },
    };
  }
}
