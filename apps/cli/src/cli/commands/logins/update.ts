import { Flags } from "@oclif/core";

import { ChangeCommand } from "@/cli/commands/bases";
import { CommandGroups } from "@/cli/commands/groups";
import { type Admitted, type CommandResult, nonBlankArg, nonBlankString } from "@/cli/core";
import { type Refusal, refusalError } from "@/cli/core/refusal";
import { Telemetered } from "@/cli/telemetry/telemetered";
import { problemLines } from "@/lib/login-updates";
import { escapeControlCharacters } from "@/lib/terminal-text";

import { refused } from "./refusals";

/** How a run that names neither a Login nor every ready one, or both, is refused. */
const WHICH_LOGIN_REFUSAL = {
  code: "E_VALIDATION",
  message: "Name one Login, or pass --all-ready",
  hint: "--only and --expected-version need the one Login they are about.",
} as const satisfies Refusal;

/**
 * The `logins update` command: make a Login serve what was saved since its last
 * update. Everything by default, or the resources `--only` names. The server
 * checks the result first, and a Login that would break keeps what it serves.
 */
export default class LoginsUpdate extends Telemetered(ChangeCommand) {
  static override description =
    "Make a Login serve what was saved.\n\nA save never changes what a Login serves; this does. The Login takes everything saved since its last update, or only the resources --only names. The result is checked first: the Login is updated, or it keeps what it serves and the command lists what stops it. --all-ready updates every Login that passes and skips the others.";
  // Listed only for a project in the pinned_logins mode, by the integrity-mode hook.
  static override hidden = true;
  static override group = CommandGroups.projectSettings;
  static override groupOrder = 10;

  static override examples = [
    "<%= config.bin %> logins update main",
    "<%= config.bin %> logins update backoffice --only policy/authentication",
    "<%= config.bin %> logins update main --dry-run",
    "<%= config.bin %> logins update --all-ready",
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
    "all-ready": Flags.boolean({
      description: "Update every Login that is ready, and skip the others.",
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
   * Updates the Login, or every ready one.
   *
   * @param input - The flags and arguments the command accepts.
   * @returns The envelope of the run.
   */
  protected async apply(input: Admitted<typeof LoginsUpdate>): Promise<CommandResult> {
    return this.send(input, false);
  }

  /**
   * Sends the update of one Login, or of every ready one.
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
    if ((args.slug === undefined) !== flags.allReady || (flags.allReady && narrowed)) {
      throw refusalError(WHICH_LOGIN_REFUSAL, {});
    }
    if (args.slug === undefined) {
      return this.everyReady(dryRun);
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
        throw refused(slug, error);
      });
    const changed = dryRun
      ? `${slug} can be updated. Nothing was changed.`
      : `Updated ${slug}. Live now.`;
    const title = result.changed.length > 0 ? changed : `${slug} is up to date. Nothing to update.`;

    return {
      status: "ok",
      data: { title, ...result },
      summary: {
        title,
        sections: [],
        lines: result.changed.map((resource) => {
          return escapeControlCharacters(`  ${resource}`);
        }),
      },
    };
  }

  /**
   * Updates every Login that is ready, and lists the ones it skipped.
   *
   * @param dryRun - Whether to check only, which reads each Login instead.
   * @returns The envelope.
   */
  private async everyReady(dryRun: boolean): Promise<CommandResult> {
    const { client, projectId } = await this.connect();
    const results = dryRun
      ? (await client.listLogins(projectId, { limit: 100 })).logins.map((login) => {
          return {
            login: login.slug,
            updated: login.ready && login.updates.length > 0,
            problems: login.problems,
          };
        })
      : (await client.updateReadyLogins(projectId)).results;
    const lines = results.flatMap((result) => {
      if (result.updated) {
        return [escapeControlCharacters(`  ${result.login}  ${dryRun ? "ready" : "updated"}`)];
      }
      if (result.problems.length === 0) {
        return [escapeControlCharacters(`  ${result.login}  up to date`)];
      }

      return [
        escapeControlCharacters(`  ${result.login}  skipped`),
        ...problemLines(result.problems),
      ];
    });
    const count = results.filter((result) => {
      return result.updated;
    }).length;
    const title = dryRun
      ? `${count} of ${results.length} Logins can be updated. Nothing was changed.`
      : `Updated ${count} of ${results.length} Logins.`;

    return {
      status: "ok",
      data: { title, results },
      summary: { title, sections: [], lines },
    };
  }
}
