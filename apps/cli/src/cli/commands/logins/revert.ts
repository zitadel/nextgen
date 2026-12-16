import { ChangeCommand } from "@/cli/commands/bases";
import { CommandGroups } from "@/cli/commands/groups";
import { type Admitted, type CommandResult, nonBlankArg, nonBlankString } from "@/cli/core";
import { relatedFlags } from "@/lib/suggestion/relations";
import { Telemetered } from "@/cli/telemetry/telemetered";

import { refused } from "./refusals";

/**
 * The `logins revert` command: make a Login serve what it
 * served at an earlier version. What was saved since stays saved.
 */
export default class LoginsRevert extends Telemetered(ChangeCommand) {
  static override description =
    "Make a Login serve what it served at an earlier version.\n\nNothing saved is removed: the Login lists it again as waiting for an update.";
  // Listed only for a project in the pinned_logins mode, by the integrity-mode hook.
  static override hidden = true;
  static override group = CommandGroups.projectSettings;
  static override groupOrder = 11;

  static override examples = [
    "<%= config.bin %> logins revert main --to dep_01KX5N7C9D2E7F0N9WD3P2E4YM6",
  ];
  static override args = {
    slug: nonBlankArg({ required: true, description: "The Login to revert." }),
  };

  static override flags = relatedFlags(
    {
      to: nonBlankString({
        description: "The version to go back to, as an earlier update of this Login answered it.",
      }),
    },
    { to: { required: true } },
  );

  /**
   * Says what the revert would do, without doing it.
   *
   * @param input - The flags and arguments the command accepts.
   * @returns The envelope of the dry run.
   */
  protected async preview({ args, flags }: Admitted<typeof LoginsRevert>): Promise<CommandResult> {
    const title = `Would revert ${args.slug} to ${flags.to}. Nothing was changed.`;

    return { status: "ok", data: { title }, summary: { title, sections: [] } };
  }

  /**
   * Reverts the Login.
   *
   * @param input - The flags and arguments the command accepts.
   * @returns The envelope of the run.
   */
  protected async apply({ args, flags }: Admitted<typeof LoginsRevert>): Promise<CommandResult> {
    const { client, projectId } = await this.connect();
    const result = await client
      .rollbackLogin(projectId, args.slug, { to_version: flags.to })
      .catch((error: unknown) => {
        throw refused(args.slug, error);
      });
    const title = `Reverted ${args.slug}. Live now.`;

    return {
      status: "ok",
      data: { title, ...result },
      summary: { title, sections: [], lines: [`version  ${result.version}`] },
    };
  }
}
