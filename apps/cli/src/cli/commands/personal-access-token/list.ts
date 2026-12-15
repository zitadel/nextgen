import { Flags } from "@oclif/core";
import { z } from "zod";

import { PersonalAccessTokenService } from "@/lib/backend";
import { ListMyPersonalAccessTokensResponse } from "@/lib/backend/schemas";
import { CommandGroups } from "@/cli/commands/groups";
import { PersonReadCommand } from "@/cli/commands/bases";
import { type Admitted, type CommandResult, nonBlankString } from "@/cli/core";
import { fieldPaths } from "@/cli/core/crud";
import { reads, type Refused, whole } from "@/cli/core/flags";
import { fieldsFlag, plainFlag } from "@/cli/core/tabulatable";
import { relatedFlags } from "@/lib/suggestion/relations";
import { Telemetered } from "@/cli/telemetry/telemetered";

/** The columns `list` renders, in order. */
const COLUMNS = ["id", "name", "scopes", "expires_at", "client_id"] as const;

/** The page sizes the server accepts. */
const LIMIT_MIN = 1;
const LIMIT_MAX = 100;

/** The page size `--limit` asks for, as the server bounds it. */
const LIMIT = {
  schema: whole.pipe(z.number().min(LIMIT_MIN).max(LIMIT_MAX)),
  refusal: {
    message: "{value} is not a valid {input}",
    hint: "Use a whole number from {min} to {max}.",
  },
  values: { min: LIMIT_MIN, max: LIMIT_MAX },
} as const satisfies Refused<number>;

/**
 * `zitadel personal-access-token list` — list your personal access tokens, newest first: their
 * names, scopes, expiry and the client that created each. Never a token.
 */
export default class PatList extends Telemetered(PersonReadCommand) {
  static override description =
    "List your personal access tokens, newest first. A token is never shown again.";
  static override group = CommandGroups.usersAndAccess;
  static override groupOrder = 12;

  static override examples = [
    "<%= config.bin %> personal-access-token list",
    "<%= config.bin %> personal-access-token list --all --json",
  ];
  static override flags = relatedFlags(
    {
      limit: Flags.custom<number>({ parse: reads(LIMIT) })({
        min: LIMIT_MIN,
        max: LIMIT_MAX,
        description: "Page size (server default 20, max 100).",
      }),
      "page-token": nonBlankString({
        description: "Continue from a previous page's next_page_token.",
      }),
      all: Flags.boolean({
        char: "a",
        description: "Fetch every page instead of one.",
      }),
      fields: fieldsFlag({
        shape: fieldPaths(ListMyPersonalAccessTokensResponse.shape.personal_access_tokens.element),
      }),
      plain: plainFlag,
    },
    { all: { exclusive: ["page-token"] } },
  );

  /**
   * Lists the signed-in person's tokens.
   *
   * @param input.flags - The paging of the list.
   * @returns The envelope of the run.
   */
  protected async execute({ flags }: Admitted<typeof PatList>): Promise<CommandResult> {
    const service = await this.asYou(PersonalAccessTokenService);
    const listed = await service.page(
      { limit: flags.limit, page_token: flags.pageToken },
      { all: flags.all },
    );
    const rows = listed.items.map((token) => {
      return {
        id: token.id,
        name: token.name,
        scopes: token.scopes.join(" "),
        expires_at: token.expires_at,
        client_id: token.client_id ?? "",
      };
    });
    return this.listed(flags, {
      columns: COLUMNS,
      rows,
      items: listed.items,
      singular: "personal access token",
      empty: "You have no personal access tokens",
      footer: [],
      page: { token: listed.next },
      extra: {},
    });
  }
}
