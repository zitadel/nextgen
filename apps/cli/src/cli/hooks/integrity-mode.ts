import type { Hook } from "@oclif/core";

import { createZitadelClient } from "@/lib/backend";
import { Environment } from "@/lib/environment";
import { Folder } from "@/lib/folder";
import { addedIn, listsCommands, replacedIn } from "@/lib/integrity-mode";
import { resolveCwd } from "@/lib/paths";
import { LocalRuntime, ZitadelRuntime } from "@/lib/server";

/** How long a list of commands waits for the project before listing everything. */
const MODE_TIMEOUT_MS = 1500;

/** The value of `--cwd` or `-c` on a command line, undefined when not given. */
function cwdOf(argv: readonly string[]): string | undefined {
  const at = argv.findIndex((word) => {
    return word === "--cwd" || word === "-c";
  });
  const joined = argv.find((word) => {
    return word.startsWith("--cwd=");
  });

  return joined?.slice("--cwd=".length) ?? (at === -1 ? undefined : argv[at + 1]);
}

/**
 * Leaves the commands a project's integrity mode replaces out of the help and
 * of `zitadel commands`. It asks the server only for a list of commands, and a
 * folder that names no project, or a server that does not answer in time,
 * lists every command.
 */
const hook: Hook<"init"> = async ({ id, argv, config }) => {
  if (!listsCommands(id)) {
    return;
  }
  try {
    const environment = await Environment.resolve({
      servers: ZitadelRuntime,
      folder: Folder.of(resolveCwd(cwdOf(argv))),
      env: process.env,
    });
    const named = environment.values.ZITADEL_URL?.value;
    const projectId = environment.values.ZITADEL_PROJECT_ID?.value;
    const token = environment.values.ZITADEL_PROJECT_SECRET?.value;
    if (named === undefined || projectId === undefined || token === undefined) {
      return;
    }
    const client = createZitadelClient({
      baseUrl: await LocalRuntime.addressFor(resolveCwd(cwdOf(argv)), named),
      token,
      signal: AbortSignal.timeout(MODE_TIMEOUT_MS),
    });
    const project = await client.getProject(projectId);
    for (const command of config.commands) {
      if (replacedIn(project.integrity_mode, command.id)) {
        command.hidden = true;
      }
      if (addedIn(project.integrity_mode, command.id)) {
        command.hidden = false;
      }
    }
  } catch {
    // A list of commands never fails for a project it could not read.
  }
};

export default hook;
