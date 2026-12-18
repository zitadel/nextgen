import { Flags } from "@oclif/core";

import { ChangeCommand } from "@/cli/commands/bases";
import { CommandGroups } from "@/cli/commands/groups";
import { type Admitted, type CommandResult, nonBlankArg, nonBlankString } from "@/cli/core";
import { type Refusal, refusalError } from "@/cli/core/refusal";
import { Telemetered } from "@/cli/telemetry/telemetered";
import { reasonLines } from "@/lib/login-updates";
import { escapeControlCharacters } from "@/lib/terminal-text";

import { refused } from "./refusals";

/** How a run that names neither a Login nor all of them, or both, is refused. */
const WHICH_LOGIN_REFUSAL = {
  code: "E_VALIDATION",
  message: "Name one Login, or pass --all",
  hint: "--only and --expected-version need the one Login they are about.",
} as const satisfies Refusal;

/**
 * The `logins update` command: make a Login serve what was saved since its last
 * update. Everything by default, or the resources `--only` names. The server
 * checks the result first, and a Login whose update fails keeps what it serves.
 */
export default class LoginsUpdate extends Telemetered(ChangeCommand) {
  static override description =
    "Make a Login serve what was saved.\n\nA save never changes what a Login serves; this does. The Login takes everything saved since its last update, or only the resources --only names. The result is checked first: the update succeeds, or the Login keeps what it serves and the command lists the reasons. --all updates every Login whose update succeeds and skips the others.";
  // Listed only for a project in the pinned_logins mode, by the integrity-mode hook.
  static override hidden = true;
  static override group = CommandGroups.projectSettings;
  static override groupOrder = 10;

  static override examples = [
    "<%= config.bin %> logins update main",
    "<%= config.bin %> logins update backoffice --only policy/authentication",
    "<%= config.bin %> logins update main --dry-run",
    "<%= config.bin %> logins update --all",
  ];
  static override args = {
    slug: nonBlankArg({ description: "The Login to update." }),
  };

  static override flags = {
    only: Flags.string({
      description:
        "Update only this resource, as kind/name (schema/end-user, policy/authentication). Repeatable.",
      multiple: true,
    }),
    all: Flags.boolean({
      description: "Update every Login whose update succeeds, and skip the others.",
      default: false,
    }),
    "expected-version": nonBlankString({
      description: "Update only if the Login is still at this version.",
    }),
  };

  /**
   * Checks the update and changes nothing.
   *
   * @param input - The flags and arguments the command accepts.
   * @returns The envelope of the dry run.
   */
  protected async preview(input: Admitted<typeof LoginsUpdate>): Promise<CommandResult> {
    return this.send(input, true);
  }

  /**
   * Updates the Login, or every Login.
   *
   * @param input - The flags and arguments the command accepts.
   * @returns The envelope of the run.
   */
  protected async apply(input: Admitted<typeof LoginsUpdate>): Promise<CommandResult> {
    return this.send(input, false);
  }

  /**
   * Sends the update of one Login, or of every Login.
   *
   * @param input - The flags and arguments the command accepts.
   * @param dryRun - Whether to check only.
   * @returns The envelope.
   * @throws {ZitadelError} When the server refuses the update.
   */
  private async send(
    { args, flags }: Admitted<typeof LoginsUpdate>,
    dryRun: boolean,
  ): Promise<CommandResult> {
    const narrowed = flags.only !== undefined || flags.expectedVersion !== undefined;
    if ((args.slug === undefined) !== flags.all || (flags.all && narrowed)) {
      throw refusalError(WHICH_LOGIN_REFUSAL, {});
    }
    if (args.slug === undefined) {
      return this.every(dryRun);
    }

    return this.one(args.slug, flags, dryRun);
  }

  /**
   * Sends the update of one Login.
   *
   * @param slug - The Login.
   * @param flags - The flags of the run.
   * @param dryRun - Whether to check only.
   * @returns The envelope.
   * @throws {ZitadelError} When the server refuses the update.
   */
  private async one(
    slug: string,
    flags: Admitted<typeof LoginsUpdate>["flags"],
    dryRun: boolean,
  ): Promise<CommandResult> {
    const { client, projectId } = await this.connect();
    const result = await client
      .updateLogin(projectId, slug, {
        ...(flags.only === undefined ? {} : { resources: [...flags.only] }),
        ...(flags.expectedVersion === undefined ? {} : { expected_version: flags.expectedVersion }),
        dry_run: dryRun,
      })
      .catch((error: unknown) => {
        throw refused(slug, error, dryRun);
      });
    const title = updateLine(slug, result.changed, dryRun);

    return {
      status: "ok",
      data: { title, ...result },
      summary: { title, sections: [] },
    };
  }

  /**
   * Updates every Login whose update succeeds, and lists the others with the reasons.
   *
   * @param dryRun - Whether to check only, which reads each Login instead.
   * @returns The envelope.
   */
  private async every(dryRun: boolean): Promise<CommandResult> {
    const { client, projectId } = await this.connect();
    const results = dryRun
      ? (await client.listLogins(projectId, { limit: 100 })).logins.map((login) => {
          const behind = login.updates.length > 0 || login.version === "";

          return {
            login: login.slug,
            updated: behind && login.update === "would_succeed",
            changed: login.updates.map((update) => {
              return update.resource;
            }),
            reasons: behind ? login.reasons : undefined,
          };
        })
      : (await client.updateAllLogins(projectId)).results;
    const lines = results.flatMap((result) => {
      if (result.updated || (result.reasons ?? []).length === 0) {
        return [updateLine(result.login, result.updated ? result.changed : [], dryRun)];
      }
      const login = escapeControlCharacters(result.login);

      return [
        dryRun
          ? `An update of ${login} would fail. Nothing would change.`
          : `Could not update ${login}. Nothing changed.`,
        ...reasonLines(result.reasons),
      ];
    });
    const count = results.filter((result) => {
      return result.updated;
    }).length;
    const title = dryRun
      ? `An update would succeed for ${count} of ${results.length} Logins. Nothing was changed.`
      : `Updated ${count} of ${results.length} Logins.`;

    return {
      status: "ok",
      data: { title, results },
      summary: { title, sections: [], lines },
    };
  }
}

/**
 * What an update of one Login did, or would do, in one line.
 *
 * @param login - The Login.
 * @param changed - The resources the update moved, or would move.
 * @param dryRun - Whether the update only checked.
 * @returns The line, safe to print.
 */
function updateLine(login: string, changed: readonly string[], dryRun: boolean): string {
  const resources = changed.join(", ");
  if (changed.length === 0) {
    return escapeControlCharacters(`${login} is up to date. Nothing to update.`);
  }

  return escapeControlCharacters(
    dryRun
      ? `An update of ${login} would succeed. It would change: ${resources}.`
      : `Updated ${login}. It now serves: ${resources}.`,
  );
}
