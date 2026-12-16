import { Flags } from "@oclif/core";

import { ChangeCommand } from "@/cli/commands/bases";
import { CommandGroups } from "@/cli/commands/groups";
import { type Admitted, type CommandResult, nonBlankArg } from "@/cli/core";
import { type Refusal, refusalError } from "@/cli/core/refusal";
import { Telemetered } from "@/cli/telemetry/telemetered";
import { loginRefusal, problemLines } from "@/lib/login-updates";
import { escapeControlCharacters } from "@/lib/terminal-text";

/** How an application the project does not have is reported. */
const NO_APPLICATION_REFUSAL = {
  code: "E_NOT_FOUND",
  message: "This project has no application {application}",
  hint: "Save the application first.",
} as const satisfies Refusal;

/** How a Login an application cannot choose is reported, with the reason. */
const NOT_SET_REFUSAL = {
  code: "E_VALIDATION",
  message: "{application} keeps the Login it had.{problems}",
  hint: "Choose a Login that was updated at least once.",
} as const satisfies Refusal;

/** How any other refusal of the request is reported. */
const REFUSED_REFUSAL = {
  code: "E_VALIDATION",
  message: "{reason}",
} as const satisfies Refusal;

/**
 * The `application set-login` command: choose the Login an application is
 * served by, and the origins that belong to the application.
 */
export default class ApplicationSetLogin extends Telemetered(ChangeCommand) {
  static override description =
    "Choose the Login an application is served by.\n\nLive at once: no Login is updated. Pass 'none' as the Login to remove it; the application is then not served.";
  // Listed only for a project in the pinned_logins mode, by the integrity-mode hook.
  static override hidden = true;
  static override group = CommandGroups.projectSettings;
  static override groupOrder = 12;

  static override examples = [
    "<%= config.bin %> application set-login web main",
    "<%= config.bin %> application set-login web main --origin https://app.acme.com",
    "<%= config.bin %> application set-login web none",
  ];
  static override args = {
    application: nonBlankArg({ required: true, description: "The application, by slug." }),
    login: nonBlankArg({ required: true, description: "The Login to choose, or 'none'." }),
  };

  static override flags = {
    origin: Flags.string({
      multiple: true,
      description:
        "A primary origin of the project that belongs to the application. Repeatable; replaces the ones it had.",
    }),
  };

  /**
   * Says what would be set, without setting it.
   *
   * @param input - The flags and arguments the command accepts.
   * @returns The envelope of the dry run.
   */
  protected async preview({ args }: Admitted<typeof ApplicationSetLogin>): Promise<CommandResult> {
    const title = `Would set the Login of ${args.application} to ${args.login}. Nothing was changed.`;

    return { status: "ok", data: { title }, summary: { title, sections: [] } };
  }

  /**
   * Sets the application's Login.
   *
   * @param input - The flags and arguments the command accepts.
   * @returns The envelope of the run.
   */
  protected async apply({
    args,
    flags,
  }: Admitted<typeof ApplicationSetLogin>): Promise<CommandResult> {
    const { client, projectId } = await this.connect();
    const { applications } = await client.queryApplications(projectId, {
      limit: 1,
      filter: [{ field: "slug", operation: "equals", value: args.application }],
    });
    const [application] = applications;
    if (application === undefined) {
      throw refusalError(NO_APPLICATION_REFUSAL, { application: args.application });
    }
    const settings = await client
      .setApplicationLogin(projectId, application.id, {
        login: args.login === "none" ? null : args.login,
        ...(flags.origin === undefined ? {} : { origins: [...flags.origin] }),
      })
      .catch((error: unknown) => {
        const refusal = loginRefusal(error);
        if (refusal === undefined) {
          throw error;
        }
        if (refusal.code === "integrity.would_break") {
          throw refusalError(
            { ...NOT_SET_REFUSAL, details: { failures: refusal.problems } },
            {
              application: args.application,
              problems: `\n${problemLines(refusal.problems).join("\n")}`,
            },
          );
        }
        throw refusalError(REFUSED_REFUSAL, { reason: escapeControlCharacters(refusal.message) });
      });
    const title =
      settings.login === null
        ? `${settings.slug} has no Login. It is not served.`
        : `${settings.slug} uses the Login ${settings.login}. Live now.`;

    return {
      status: "ok",
      data: { title, ...settings },
      summary: {
        title,
        sections: [],
        lines:
          settings.origins.length === 0
            ? []
            : [escapeControlCharacters(`origins  ${settings.origins.join(", ")}`)],
      },
    };
  }
}
