import { Flags } from "@oclif/core";

import { openInBrowser } from "@/lib/browser";
import { announce, section } from "@/lib/ui";
import { escapeControlCharacters } from "@/lib/terminal-text";
import { CommandGroups } from "@/cli/commands/groups";
import { PersonChangeCommand } from "@/cli/commands/bases";
import type { Admitted, CommandResult } from "@/cli/core";
import { dryRunResult } from "@/cli/core/crud/shared";
import { Telemetered } from "@/cli/telemetry/telemetered";

/** How long `login` waits for the browser by default, in seconds. */
const DEFAULT_TIMEOUT_SECONDS = 300;

/**
 * `zitadel login` — sign in to a server as yourself, in the browser.
 *
 * The CLI is a public OAuth client of the server's platform issuer: the
 * authorization code flow with PKCE and a loopback redirect, as a native app
 * signs in (RFC 8252). The browser signs in through the server's own login and
 * asks you which scopes to grant, so the CLI never sees a password. The tokens
 * are kept in the CLI's config directory and refreshed as they expire; the
 * commands that act as you use them: `personal-access-token`, and `api` and
 * the resource commands where the folder's secret does not reach the project
 * (`EnvironmentCommand`).
 */
export default class Login extends Telemetered(PersonChangeCommand) {
  static override description =
    "Sign in to a Zitadel server as yourself, in the browser.\n\nThe browser signs you in through the server's own login and asks which scopes to grant. The sign-in is kept in the CLI's config directory, outside every project, and refreshed as it expires. The commands that act as you use it: personal-access-token, and api and the resource commands, such as connection create, on the project --project names. A read in a folder that names its project but holds no project secret acts as you too, on the folder's project. The platform commands, such as platform user list, act as you on the platform's own users, teams and sessions.";
  static override group = CommandGroups.usersAndAccess;
  static override groupOrder = 10;

  static override examples = [
    "<%= config.bin %> login",
    "<%= config.bin %> login --server https://example.zitadel.cloud",
    "<%= config.bin %> login --no-open",
  ];
  static override flags = {
    "no-open": Flags.boolean({
      description: "Print the sign-in link instead of opening a browser.",
    }),
    timeout: Flags.integer({
      min: 1,
      description: `Seconds to wait for the browser. Defaults to ${DEFAULT_TIMEOUT_SECONDS}.`,
    }),
  };

  protected async preview(): Promise<CommandResult> {
    const dryRun = dryRunResult({
      verb: "sign in to",
      topic: "login",
      noun: this.meta.source,
      next: await this.realRun(),
    });
    return { ...dryRun, data: { ...(dryRun.data as object), server: this.meta.source } };
  }

  /**
   * Signs the person in. The link is said on a terminal and to a pipe alike,
   * so an agent running the CLI can hand it to the person, and a browser opens
   * on it unless `--no-open`, a `--json` run's included, which says no link.
   * Every run waits for the browser until `--timeout`.
   *
   * @param input - The flags.
   * @returns Who signed in, and where the sign-in is kept.
   */
  protected async apply({ flags }: Admitted<typeof Login>): Promise<CommandResult> {
    const server = this.meta.source;
    const signIn = this.signIn();
    const stored = await signIn.start(
      async (url) => {
        announce(`Open this link to sign in to ${escapeControlCharacters(server)}:`);
        announce(escapeControlCharacters(url));
        if (!flags.noOpen) {
          await openInBrowser(url);
        }
      },
      (flags.timeout ?? DEFAULT_TIMEOUT_SECONDS) * 1000,
    );

    const title = `Signed in to ${server}`;
    return {
      status: "ok",
      data: {
        title,
        server,
        user_id: stored.user_id,
        issuer: stored.issuer,
        client_id: stored.client_id,
        scopes: stored.scopes,
        access_token_expires_at: stored.access_token_expires_at,
        has_refresh_token: stored.refresh_token !== undefined,
        stored_at: signIn.location,
      },
      next: { commands: [this.suggest({ id: "personal-access-token:create" })] },
      summary: {
        title: escapeControlCharacters(title),
        sections: [
          section(undefined, ["User", escapeControlCharacters(stored.user_id)]),
          section(undefined, [
            "Scopes",
            escapeControlCharacters(stored.scopes.join(" ") || "none"),
          ]),
          section(undefined, ["Kept in", escapeControlCharacters(signIn.location)]),
        ],
      },
    };
  }
}
