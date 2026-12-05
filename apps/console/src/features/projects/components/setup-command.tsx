import { useState } from "react";

import { cliSetup } from "@/components/cli-hint";
import { MONO_VALUE } from "@/components/typography";
import { CopyButton } from "@/components/ui/copy-button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { trackEvent } from "@/addon/analytics";
import { serverOrigin } from "@/api/server-origin";

import { useRegions } from "../regions";

/**
 * The CLI's `setup` command, naming this console's server, with its copy
 * button: how a project is created, wherever the console says so.
 *
 * Wraps rather than scrolls: a `--server` origin can outrun its box, and the
 * button copies the command whole either way. `wrap-anywhere` breaks at a
 * space first, so the origin stays in one piece unless it is longer than a
 * line.
 *
 * On a server whose database has regions it asks which one the project lives
 * in first, the primary region preselected, and names any other with
 * `--region`: the region cannot be changed after the project is created.
 */
const REGION_LABEL = "setup-command-region";

export function SetupCommand() {
  const regions = useRegions();
  const [chosen, setChosen] = useState<string>();
  const primary = regions.find((region) => region.primary)?.name;
  const region = chosen ?? primary;
  const command = cliSetup(serverOrigin(), region === primary ? undefined : region);

  return (
    <div className="flex flex-col gap-2">
      {regions.length > 1 && (
        <div className="flex items-center justify-between gap-3 text-sm">
          <span id={REGION_LABEL} className="text-foreground">
            Data region
          </span>
          <Select value={region} onValueChange={setChosen}>
            <SelectTrigger aria-labelledby={REGION_LABEL} className="w-56">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {regions.map((option) => (
                <SelectItem key={option.name} value={option.name}>
                  {option.primary ? `${option.name} (primary)` : option.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
      )}
      <CommandLine command={command} />
    </div>
  );
}

function CommandLine({ command }: { command: string }) {
  return (
    <div className="flex items-start gap-2 rounded-md border border-border bg-muted pr-1 pl-3">
      <span aria-hidden className={`py-1.5 ${MONO_VALUE} text-muted-foreground`}>
        $
      </span>
      <code className={`min-w-0 flex-1 py-1.5 ${MONO_VALUE} text-foreground wrap-anywhere`}>
        {command}
      </code>
      {/* The console's one call to action: the copy is what reaches the
          terminal, so it is reported (addon/analytics.ts). */}
      <CopyButton
        value={command}
        label="Copy the setup command"
        size="sm"
        onCopied={() => trackEvent("copied_command", { page: "projects", snippet: "setup" })}
      />
    </div>
  );
}
