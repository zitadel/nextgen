import { PlatformAdminService } from "@/lib/backend";
import { CommandGroups } from "@/cli/commands/groups";
import { PersonReadCommand } from "@/cli/commands/bases";
import type { Admitted, CommandResult } from "@/cli/core";
import { fieldsFlag, plainFlag } from "@/cli/core/tabulatable";
import { Telemetered } from "@/cli/telemetry/telemetered";

/** The columns `list` renders, in order. */
const COLUMNS = ["user_id", "root", "grantor", "created_at"] as const;

/**
 * `zitadel platform admin list` — list the deployment's platform admins, the
 * root account first. Only a platform admin reads them, as themselves.
 *
 * Making or ending a platform admin takes a fresh sign-in in the console, not
 * a token (ADR 098 §3), so the CLI only lists them.
 */
export default class PlatformAdminList extends Telemetered(PersonReadCommand) {
  static override description =
    "List the platform admins. Add or remove one in the console, which asks you to sign in again.";
  static override group = CommandGroups.platformAccounts;
  static override groupOrder = 4;

  static override examples = [
    "<%= config.bin %> platform admin list",
    "<%= config.bin %> platform admin list --json",
  ];
  static override flags = {
    fields: fieldsFlag({
      fallback: ["user_id"],
      shape: {
        known: new Set(["user_id", "root", "grantor", "role_assignment_id", "created_at"]),
        open: [],
      },
    }),
    plain: plainFlag,
  };

  /**
   * Lists the platform admins as the signed-in person.
   *
   * @param input - The flags of the run.
   * @returns The platform admins, as a list.
   */
  protected async execute({ flags }: Admitted<typeof PlatformAdminList>): Promise<CommandResult> {
    const service = await this.asYou(PlatformAdminService);
    const admins = await service.list();
    const rows = admins.map((admin) => {
      return {
        user_id: admin.user_id,
        root: admin.root ? "yes" : "",
        grantor: admin.grantor,
        created_at: admin.created_at,
      };
    });

    return this.listed(flags, {
      columns: COLUMNS,
      rows,
      items: admins,
      singular: "platform admin",
      empty: "No platform admins",
      footer: [],
      page: null,
      extra: {},
    });
  }
}
