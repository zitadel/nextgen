import { ReadCommand } from "@/cli/commands/bases";
import { CommandGroups } from "@/cli/commands/groups";
import { type Admitted, type CommandResult, nonBlankArg } from "@/cli/core";
import { Telemetered } from "@/cli/telemetry/telemetered";
import { loginStandingLines } from "@/lib/login-updates";
import { escapeControlCharacters } from "@/lib/terminal-text";

import { refused } from "./refusals";

/**
 * The `logins status` command: one Login: whether an update would succeed,
 * what it serves, the applications that use it and each change saved since.
 */
export default class LoginsStatus extends Telemetered(ReadCommand) {
  static override description = "Show what a Login serves and whether an update would succeed.";
  // Listed only for a project in the pinned_logins mode, by the integrity-mode hook.
  static override hidden = true;
  static override group = CommandGroups.projectSettings;
  static override groupOrder = 9;

  static override examples = ["<%= config.bin %> logins status main"];
  static override args = {
    slug: nonBlankArg({ required: true, description: "The Login to show." }),
  };

  /**
   * Reads one Login.
   *
   * @param input - The flags and arguments the command accepts.
   * @returns The Login.
   */
  protected async execute({ args }: Admitted<typeof LoginsStatus>): Promise<CommandResult> {
    const { client, projectId } = await this.connect();
    const login = await client.getLogin(projectId, args.slug).catch((error: unknown) => {
      throw refused(args.slug, error);
    });
    const lines = [
      ...loginStandingLines(login),
      "",
      `flows    ${login.flows.join(", ")}`,
      `version  ${login.version === "" ? "none: never updated" : login.version}`,
      "",
      login.applications.length === 0 ? "No application uses it." : "Used by:",
      ...login.applications.map((application) => {
        return `  ${application.slug}  ${application.origins.join(", ")}`.trimEnd();
      }),
    ].map((line) => {
      return escapeControlCharacters(line);
    });
    if (login.updates.length > 0) {
      lines.push("", "Changes since its last update:");
      for (const update of login.updates) {
        const alone = update.update === "would_succeed" ? "would succeed" : "would fail";
        lines.push(escapeControlCharacters(`  ${update.resource}  updating only this ${alone}`));
      }
    }
    const waiting = login.updates.length > 0 || login.version === "";
    const title = `Login ${login.slug}`;
    const commands =
      waiting && login.update === "would_succeed"
        ? [this.suggest({ id: "logins:update", args: { slug: login.slug } })]
        : [];

    return {
      status: "ok",
      data: { title, ...login },
      summary: { title, sections: [], lines },
      next: { commands },
    };
  }
}
