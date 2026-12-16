import { ReadCommand } from "@/cli/commands/bases";
import { CommandGroups } from "@/cli/commands/groups";
import { type Admitted, type CommandResult, nonBlankArg } from "@/cli/core";
import { Telemetered } from "@/cli/telemetry/telemetered";
import { problemLines } from "@/lib/login-updates";
import { escapeControlCharacters } from "@/lib/terminal-text";

import { refused } from "./refusals";

/**
 * The `logins status` command: one Login: what it serves, the applications
 * that use it, each saved resource that waits for it, and what stops an update.
 */
export default class LoginsStatus extends Telemetered(ReadCommand) {
  static override description = "Show what a Login serves and what waits for it.";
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
      lines.push("", "Saved since, not served yet:");
      for (const update of login.updates) {
        lines.push(
          escapeControlCharacters(
            `  ${update.resource}  ${update.ready ? "ready" : "not ready on its own"}`,
          ),
        );
      }
    }
    const waiting = login.updates.length > 0 || login.version === "";
    const title = waiting
      ? `${login.slug} is ${login.ready ? "ready to update" : "not ready"}`
      : `${login.slug} is up to date`;
    if (waiting && !login.ready) {
      lines.push("", "An update of everything is stopped by:", ...problemLines(login.problems));
    }
    const commands =
      waiting && login.ready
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
