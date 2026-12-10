import type { EnvironmentCommand } from "@/cli/core";
import { nonBlankString } from "@/cli/core/flags";
import type { CommandClass } from "@/lib/oclif/command-class";

/**
 * `--project`: the one flag every {@link OnAProject} command takes, declared
 * once so every command carries the same one.
 */
const PROJECT_FLAG = nonBlankString({
  description:
    "Act on this project instead of the one the folder is linked to. The folder's project secret is sent only to its own project; any other is acted on as you, with your sign-in or with ZITADEL_TOKEN.",
  helpValue: "<project-id>",
});

/**
 * Marks a command that acts on one project, and lets it name another than the
 * folder's: `--project proj_…` wins over the folder, which wins over the
 * project `zitadel project use` chose. Which credential reaches the project
 * is the environment's to say (`EnvironmentCommand`): the folder's secret
 * where it is for that project, you everywhere else.
 *
 * oclif reads a command's statics up the chain of classes only while each
 * declares a static of its own, so the class this returns declares the two it
 * passes on, `baseFlags` and `enableJsonFlag`.
 *
 * @param Base - The command class to extend.
 * @returns The class, taking a project.
 */
export function OnAProject<
  TBase extends CommandClass<EnvironmentCommand> &
    Pick<typeof EnvironmentCommand, "baseFlags" | "enableJsonFlag" | "targetsProject">,
>(Base: TBase) {
  abstract class ProjectNaming extends Base {
    static override baseFlags = { ...Base.baseFlags, project: PROJECT_FLAG };
    static override enableJsonFlag = Base.enableJsonFlag;
    static override targetsProject = true;
  }
  return ProjectNaming;
}
