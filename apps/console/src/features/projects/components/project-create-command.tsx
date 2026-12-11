import { cliProjectCreate } from "@/components/cli-hint";
import { CopyBlock } from "@/components/copy-block";
import { trackEvent } from "@/addon/analytics";
import { serverOrigin } from "@/api/server-origin";

/**
 * The CLI's `project create` command, naming this console's server, with its
 * copy button: how a project is created, wherever the console says so.
 */
export function ProjectCreateCommand() {
  return (
    <CopyBlock
      prompt
      value={cliProjectCreate(serverOrigin())}
      label="Copy the project create command"
      // The console's one call to action: the copy is what reaches the
      // terminal, so it is reported (addon/analytics.ts).
      onCopied={() => trackEvent("copied_command", { page: "projects", snippet: "project_create" })}
    />
  );
}
