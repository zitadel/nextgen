import { PlatformCellService } from "@/lib/backend";
import { CommandGroups } from "@/cli/commands/groups";
import { PersonReadCommand } from "@/cli/commands/bases";
import type { Admitted, CommandResult } from "@/cli/core";
import { fieldsFlag, plainFlag } from "@/cli/core/tabulatable";
import { Telemetered } from "@/cli/telemetry/telemetered";

/** The columns `list` renders, in order. */
const COLUMNS = ["id", "jurisdiction", "url", "state", "created_at"] as const;

/**
 * `zitadel platform cell list` — list the deployment's cells, oldest first
 * (ADR 102 §7). Only a platform admin reads them, as themselves.
 *
 * Adding a cell answers its one-time join token, so it takes a fresh sign-in
 * in the console, not a token, as making a platform admin does (ADR 098 §3):
 * the CLI only lists them.
 */
export default class PlatformCellList extends Telemetered(PersonReadCommand) {
  static override description =
    "List the cells of the deployment, oldest first. Add one in the console, which asks you to sign in again.";
  static override group = CommandGroups.platformAccounts;
  static override groupOrder = 5;

  static override examples = [
    "<%= config.bin %> platform cell list",
    "<%= config.bin %> platform cell list --json",
  ];
  static override flags = {
    fields: fieldsFlag({
      fallback: ["id"],
      shape: {
        known: new Set(["id", "jurisdiction", "url", "state", "created_at", "updated_at"]),
        open: [],
      },
    }),
    plain: plainFlag,
  };

  /**
   * Lists the cells as the signed-in person.
   *
   * @param input - The flags of the run.
   * @returns The cells, as a list.
   */
  protected async execute({ flags }: Admitted<typeof PlatformCellList>): Promise<CommandResult> {
    const service = await this.asYou(PlatformCellService);
    const cells = await service.list();
    const rows = cells.map((cell) => {
      return {
        id: cell.id,
        jurisdiction: cell.jurisdiction,
        url: cell.url,
        state: cell.state,
        created_at: cell.created_at,
      };
    });

    return this.listed(flags, {
      columns: COLUMNS,
      rows,
      items: cells,
      singular: "cell",
      empty: "No cells",
      footer: [],
      page: null,
      extra: {},
    });
  }
}
