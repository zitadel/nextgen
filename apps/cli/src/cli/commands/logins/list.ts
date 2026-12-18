import { ReadCommand } from "@/cli/commands/bases";
import { CommandGroups } from "@/cli/commands/groups";
import type { CommandResult } from "@/cli/core";
import { Telemetered } from "@/cli/telemetry/telemetered";
import { loginStandingLines } from "@/lib/login-updates";

/**
 * The `logins list` command: the project's Logins, each with the changes saved
 * since its last update and whether an update would succeed.
 */
export default class LoginsList extends Telemetered(ReadCommand) {
  static override description =
    "List the project's Logins and whether an update of each would succeed.";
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
    const lines = logins.flatMap((login) => {
      return loginStandingLines(login);
    });
    const title = logins.length === 0 ? "No Logins" : `${logins.length} Logins`;

    return {
      status: "ok",
      data: { title, logins },
      summary: { title, sections: [], lines },
    };
  }
}
