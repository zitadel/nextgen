import { CommandGroups } from "@/cli/commands/groups";
import { PersonChangeCommand } from "@/cli/commands/bases";
import type { CommandResult } from "@/cli/core";
import { dryRunResult } from "@/cli/core/crud/shared";
import { escapeControlCharacters } from "@/lib/terminal-text";
import { Telemetered } from "@/cli/telemetry/telemetered";

/**
 * `zitadel logout` — forget your sign-in at a server on this machine.
 *
 * The stored tokens are deleted. Where the server publishes a revocation
 * endpoint the refresh token is revoked there too, which ends the grant; a
 * server without one keeps the grant until its refresh token expires
 * (ADR 095 §5). Personal access tokens are not touched: revoke those with
 * `zitadel personal-access-token revoke`.
 */
export default class Logout extends Telemetered(PersonChangeCommand) {
  static override description =
    "Forget your sign-in at a Zitadel server on this machine.\n\nYour personal access tokens keep working; revoke them with personal-access-token revoke.";
  static override group = CommandGroups.usersAndAccess;
  static override groupOrder = 14;

  static override examples = [
    "<%= config.bin %> logout",
    "<%= config.bin %> logout --server https://example.zitadel.cloud",
  ];

  protected async preview(): Promise<CommandResult> {
    return dryRunResult({
      verb: "sign out of",
      topic: "login",
      noun: this.meta.source,
      next: await this.realRun(),
    });
  }

  /**
   * Forgets the sign-in, revoking its refresh token where the server can.
   *
   * @returns What was forgotten.
   */
  protected async apply(): Promise<CommandResult> {
    const server = this.meta.source;
    const signIn = this.signIn();
    const { removed, revoked } = await signIn.forget();
    if (removed === undefined) {
      return {
        status: "skipped",
        reason: "not-signed-in",
        data: { server, signed_out: false, revoked: false },
        summary: {
          title: escapeControlCharacters(`You were not signed in to ${server}`),
          sections: [],
        },
      };
    }
    const title = `Signed out of ${server}`;
    return {
      status: "ok",
      data: { title, server, signed_out: true, revoked },
      summary: {
        title: escapeControlCharacters(title),
        sections: [],
        lines: [
          revoked
            ? "The server ended the sign-in's grant."
            : "The server cannot end the grant yet; the sign-in is forgotten on this machine.",
          "Your personal access tokens keep working until they expire or you revoke them.",
        ],
      },
      next: { commands: [this.suggest({ id: "personal-access-token:list" })] },
    };
  }
}
