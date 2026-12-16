import { Flags } from "@oclif/core";

import { ChangeCommand } from "@/cli/commands/bases";
import { CommandGroups } from "@/cli/commands/groups";
import { type Admitted, type CommandResult, nonBlankArg } from "@/cli/core";
import { relatedFlags } from "@/lib/suggestion/relations";
import { Telemetered } from "@/cli/telemetry/telemetered";

import { refused } from "./refusals";

/**
 * The `logins create` command: name a Login: the origins it serves and
 * the flows it serves there. It serves nothing until its first update.
 */
export default class LoginsCreate extends Telemetered(ChangeCommand) {
  static override description =
    "Create a Login: the origins it serves and the flows it serves there.\n\nAn origin belongs to one Login. The Login serves nothing until its first update.";
  // Listed only for a project in the pinned_logins mode, by the integrity-mode hook.
  static override hidden = true;
  static override group = CommandGroups.projectSettings;
  static override groupOrder = 7;

  static override examples = [
    "<%= config.bin %> logins create main --origin https://app.acme.com --flow main-login",
  ];
  static override args = {
    slug: nonBlankArg({ required: true, description: "The Login's name." }),
  };

  static override flags = relatedFlags(
    {
      origin: Flags.string({
        multiple: true,
        description: "A primary origin of the project the Login serves. Repeatable.",
      }),
      flow: Flags.string({
        multiple: true,
        description: "A flow the Login serves, by name. Repeatable.",
      }),
    },
    { origin: { required: true }, flow: { required: true } },
  );

  /**
   * Says what would be created, without creating it.
   *
   * @param input - The flags and arguments the command accepts.
   * @returns The envelope of the dry run.
   */
  protected async preview({ args }: Admitted<typeof LoginsCreate>): Promise<CommandResult> {
    const title = `Would create the Login ${args.slug}. Nothing was changed.`;

    return { status: "ok", data: { title }, summary: { title, sections: [] } };
  }

  /**
   * Creates the Login.
   *
   * @param input - The flags and arguments the command accepts.
   * @returns The envelope of the run.
   */
  protected async apply({ args, flags }: Admitted<typeof LoginsCreate>): Promise<CommandResult> {
    const { client, projectId } = await this.connect();
    const login = await client
      .createLogin(projectId, {
        slug: args.slug,
        origins: [...flags.origin],
        flows: [...flags.flow],
      })
      .catch((error: unknown) => {
        throw refused(args.slug, error);
      });
    const title = `Created the Login ${login.slug}. It serves nothing until it is updated.`;

    return {
      status: "ok",
      data: { title, ...login },
      summary: { title, sections: [] },
      next: { commands: [this.suggest({ id: "logins:update", args: { slug: login.slug } })] },
    };
  }
}
