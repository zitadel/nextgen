import { Flags } from "@oclif/core";

import { ProjectService } from "@/lib/backend";
import { DefaultProject } from "@/lib/default-project";
import { escapeControlCharacters } from "@/lib/terminal-text";
import { section } from "@/lib/ui";
import { CommandGroups } from "@/cli/commands/groups";
import { PersonChangeCommand } from "@/cli/commands/bases";
import type { Admitted, CommandResult } from "@/cli/core";
import { dryRunResult } from "@/cli/core/crud/shared";
import { nonBlankArg } from "@/cli/core/flags";
import { Promptable } from "@/cli/core/promptable";
import { type Refusal, refusalError } from "@/cli/core/refusal";
import { ranByAgent } from "@/cli/core/environment-command";
import { Telemetered } from "@/cli/telemetry/telemetered";

/** How a bare `project use` is refused when it cannot ask. */
const NO_PROJECT_REFUSAL = {
  message: "Name the project to use",
  hint: "Pass its id; `zitadel project list` lists the projects you can act on.",
  next: [{ id: "project:list" }],
} as const satisfies Refusal;

/** How a bare `project use` is refused when the person has no project. */
const NO_PROJECTS_REFUSAL = {
  message: "You can act on no project on {server} yet",
  hint: "Create one with `zitadel project create`, or ask someone with a project to invite you.",
} as const satisfies Refusal;

/** How `project use` refuses an id and `--unset` together. */
/**
 * How a coding agent is refused `project use`: the choice decides where the
 * person's later commands act, so only the person makes it, in their own
 * terminal.
 */
const AGENT_REFUSAL = {
  message: "An agent does not choose the project for the person's later commands",
  hint: "Pass --project with the project's id on each command instead.",
} as const satisfies Refusal;

/**
 * How `project use` is refused a server only a file in the folder names: the
 * choice makes that server one `ZITADEL_TOKEN` is sent to, and anyone who can
 * commit to the folder writes its files.
 */
const FOLDER_SERVER_REFUSAL = {
  message: "{server} is named only by {source}, so it is not chosen",
  hint: "Pass --server {server} to choose a project on it.",
} as const satisfies Refusal;

/** Where a server may come from for `project use` to keep it. */
const SERVER_SOURCES_TO_KEEP: ReadonlySet<string> = new Set(["--server", "process environment"]);

const BOTH_REFUSAL = {
  message: "Name a project or pass --unset, not both",
} as const satisfies Refusal;

/**
 * `zitadel project use [project_id]` — choose the project commands act on
 * where nothing else names one, as `gcloud config set project` does. It is the
 * last place a project command looks: `--project` wins, and so does a folder
 * linked to a project. It is kept per person in the CLI's config directory,
 * with the server it was chosen on, and acts as you, so the project must be
 * one of yours. An agent acting as you still names the project on every
 * command.
 */
export default class ProjectUse extends Telemetered(Promptable(PersonChangeCommand)) {
  static override description =
    "Choose the project commands act on outside a linked folder. --project and a folder linked to a project still win; an agent always names its project with --project.";
  static override group = CommandGroups.projectSettings;
  static override groupOrder = 1;

  static override examples = [
    "<%= config.bin %> project use",
    "<%= config.bin %> project use proj_01JD3B7K2M9P4R6T8V0X2Z4C6E",
    "<%= config.bin %> project use --unset",
  ];
  static override args = {
    project_id: nonBlankArg({
      description: "The project to use, proj_…. Omit it to pick one of yours.",
    }),
  };
  static override flags = {
    unset: Flags.boolean({
      description: "Forget the project chosen, so only a folder or --project names one.",
    }),
  };

  /**
   * Says which project would be chosen, without choosing it.
   *
   * @param input - The arguments and flags of the run.
   * @returns The dry run's envelope.
   */
  protected async preview({ args, flags }: Admitted<typeof ProjectUse>): Promise<CommandResult> {
    this.refuseConflicts(args.projectId, flags.unset);
    if (flags.unset) {
      return dryRunResult({
        verb: "forget",
        topic: "project",
        noun: "the project chosen",
        next: await this.realRun(),
      });
    }
    if (args.projectId === undefined) {
      throw refusalError(NO_PROJECT_REFUSAL, {});
    }
    return dryRunResult({
      verb: "use",
      topic: "project",
      id: args.projectId,
      next: await this.realRun(),
    });
  }

  /**
   * Chooses the project, after checking it is one you can act on. A person is
   * offered their projects when none is named, and a script is told to name
   * one.
   *
   * @param input - The arguments and flags of the run.
   * @returns The run's envelope.
   */
  protected async apply({ args, flags }: Admitted<typeof ProjectUse>): Promise<CommandResult> {
    this.refuseConflicts(args.projectId, flags.unset);
    if (ranByAgent(process.env)) {
      throw refusalError(AGENT_REFUSAL, {});
    }
    if (flags.unset) {
      const forgotten = await DefaultProject.required(this.env).forget();
      const title =
        forgotten === undefined
          ? "No project was chosen"
          : `Forgot ${escapeControlCharacters(forgotten.project_id)}; only a linked folder or --project names a project now`;
      return {
        status: "ok",
        data: { title, project_id: forgotten?.project_id ?? null },
        summary: { title, sections: [] },
      };
    }
    if (args.projectId === undefined && this.nonInteractive) {
      throw refusalError(NO_PROJECT_REFUSAL, {});
    }
    const server = this.meta.source;
    if (this.serverNamedBy !== undefined && !SERVER_SOURCES_TO_KEEP.has(this.serverNamedBy)) {
      throw refusalError(FOLDER_SERVER_REFUSAL, { server, source: this.serverNamedBy });
    }
    const service = await this.asYou(ProjectService);
    const projectId = args.projectId ?? (await this.pick(server));
    // A project you cannot read is refused here, by the server, rather than on
    // the first command that would act on it.
    const project = await service.get(projectId);
    const chosen = await DefaultProject.required(this.env).choose(server, project.id);
    const title = `Using ${escapeControlCharacters(project.id)} outside a linked folder`;
    return {
      status: "ok",
      data: { title, project_id: project.id, name: project.name, server: chosen.server },
      summary: {
        title,
        sections: [
          section(undefined, ["Name", escapeControlCharacters(project.name)]),
          section(undefined, ["Server", escapeControlCharacters(chosen.server)]),
        ],
      },
      next: { commands: [this.suggest({ id: "project:list" })] },
    };
  }

  /**
   * Refuses an id beside `--unset`.
   *
   * @param projectId - The project named, if one was.
   * @param unset - Whether `--unset` was given.
   */
  private refuseConflicts(projectId: string | undefined, unset: boolean): void {
    if (projectId !== undefined && unset) {
      throw refusalError(BOTH_REFUSAL, {});
    }
  }

  /**
   * Asks which of your projects to use: the first page of them, the
   * platform's own left out.
   *
   * @param server - The server they are on.
   * @returns The project's id.
   */
  private async pick(server: string): Promise<string> {
    const client = await this.yourClient();
    const listed = (await client.listMyProjects({ exclude_platform: true, limit: 100 })).projects;
    if (listed.length === 0) {
      throw refusalError(NO_PROJECTS_REFUSAL, { server });
    }
    return this.ask.select({
      name: "project id",
      message: "Which project would you like to use?",
      retry: this.suggest({ id: "project:list" }),
      options: listed.map((project) => {
        return {
          value: project.id,
          label: project.id,
          hint: escapeControlCharacters(project.name),
        };
      }),
    });
  }
}
