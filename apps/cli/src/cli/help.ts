import { GroupedHelp } from "@/cli/core/help";

import { COMMAND_SECTIONS } from "@/cli/commands/groups";

/**
 * The CLI's root help: the generic grouped screen, under this CLI's halves
 * (project commands, platform commands) and groups.
 * Wired in via `oclif.helpClass` in `package.json`.
 */
export default class ZitadelHelp extends GroupedHelp {
  protected override readonly sections = COMMAND_SECTIONS;
}
