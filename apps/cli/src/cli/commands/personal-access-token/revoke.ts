import { Args } from "@oclif/core";

import { type PersonalAccessToken, PersonalAccessTokenService } from "@/lib/backend";
import { CommandGroups } from "@/cli/commands/groups";
import { PersonChangeCommand } from "@/cli/commands/bases";
import { Destructive } from "@/cli/core/destructive";
import type { Admitted, CommandResult } from "@/cli/core";
import { dryRunResult } from "@/cli/core/crud/shared";
import { deletedData } from "@/cli/core/envelope";
import { type Refused, taken } from "@/cli/core/flags";
import { Promptable } from "@/cli/core/promptable";
import { type Refusal, refusalError } from "@/cli/core/refusal";
import { escapeControlCharacters } from "@/lib/terminal-text";
import { Telemetered } from "@/cli/telemetry/telemetered";
import { personalAccessTokenIdSchema } from "./id";

/**
 * The token `personal-access-token revoke` revokes, as the API spells its id. It is annotated
 * because its `next` names this topic's list, which would make the type
 * circular.
 */
const TOKEN_ID: Refused<string> = {
  schema: personalAccessTokenIdSchema,
  refusal: {
    message: "Invalid {input}: {problem}",
    hint: "Find one with `zitadel personal-access-token list`.",
    next: [{ id: "personal-access-token:list" }],
    details: { argument: "{input}" },
  },
};

/** How a bare revoke is refused when it cannot pick. */
const NO_ID_REFUSAL = {
  message: "Name the personal access token to revoke",
  hint: "Pass its id; find one with `zitadel personal-access-token list`.",
  next: [{ id: "personal-access-token:list" }],
} as const satisfies Refusal;

/** How a bare revoke is refused when the person has no token. */
const NOTHING_TO_REVOKE_REFUSAL = {
  message: "You have no personal access tokens",
  next: [{ id: "personal-access-token:create" }],
} as const satisfies Refusal;

/**
 * `zitadel personal-access-token revoke [token_id]` — revoke one of your personal access
 * tokens: it stops working on its next call. Without an id it offers your
 * tokens to pick from.
 */
export default class PatRevoke extends Telemetered(
  Destructive(
    Promptable(PersonChangeCommand),
    "Revoke the token without the confirmation prompt. Required when non-interactive.",
  ),
) {
  static override description =
    "Revoke one of your personal access tokens, so it stops working at once.";
  static override group = CommandGroups.usersAndAccess;
  static override groupOrder = 13;

  static override examples = [
    "<%= config.bin %> personal-access-token revoke",
    "<%= config.bin %> personal-access-token revoke tkn_01JD3B7K2M9P4R6T8V0X2Z4C6E --force",
  ];
  static override args = {
    token_id: Args.custom<string>({ parse: taken(TOKEN_ID) })({
      description: "The token to revoke, tkn_…. Omit it to pick one of yours.",
    }),
  };

  /**
   * Says which token would be revoked, without revoking it.
   *
   * @param input - The arguments of the run.
   * @returns The dry run's envelope.
   */
  protected async preview({ args }: Admitted<typeof PatRevoke>): Promise<CommandResult> {
    if (args.tokenId === undefined) {
      throw refusalError(NO_ID_REFUSAL, {});
    }
    return dryRunResult({
      verb: "revoke",
      topic: "personal access token",
      id: args.tokenId,
      next: await this.realRun(),
    });
  }

  /**
   * Revokes the token, after asking. A person is offered their tokens when
   * none is named, and a script is told to name one.
   *
   * @param input - The arguments of the run.
   * @returns The run's envelope.
   */
  protected async apply({ args }: Admitted<typeof PatRevoke>): Promise<CommandResult> {
    if (args.tokenId === undefined && this.nonInteractive) {
      throw refusalError(NO_ID_REFUSAL, {});
    }
    const service = await this.asYou(PersonalAccessTokenService);
    const listed: readonly PersonalAccessToken[] =
      args.tokenId === undefined ? (await service.page({}, { all: true })).items : [];
    if (args.tokenId === undefined && listed.length === 0) {
      throw refusalError(NOTHING_TO_REVOKE_REFUSAL, {});
    }
    const tokenId =
      args.tokenId ??
      (await this.ask.select({
        name: "token id",
        message: "Which personal access token would you like to revoke?",
        retry: this.suggest({ id: "personal-access-token:list" }),
        options: listed.map((token) => {
          return {
            value: token.id,
            label: token.id,
            hint: escapeControlCharacters(`${token.name}, expires ${token.expires_at}`),
          };
        }),
      }));

    return await this.confirmed({
      verb: "revoke",
      name: `revoke ${tokenId}`,
      message: () => {
        return `Revoke ${tokenId}? Whatever uses it stops working at once.`;
      },
      arguments: [tokenId],
      prepare: async () => {
        return {};
      },
      apply: async () => {
        await service.revoke(tokenId);
        const title = `Revoked ${escapeControlCharacters(tokenId)}; it no longer works`;
        return {
          status: "ok",
          data: deletedData({ title, id: tokenId }),
          summary: { title, sections: [] },
        };
      },
    });
  }
}
