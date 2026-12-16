import { useId, useState } from "react";

import { CLI_LOGIN, cliProjectCreate } from "@/components/cli-hint";
import { MONO_VALUE } from "@/components/typography";
import { CopyButton } from "@/components/ui/copy-button";
import { Field, FieldLabel } from "@/components/ui/field";
import { InlineCode } from "@/components/ui/inline-code";
import { trackEvent } from "@/addon/analytics";
import { serverOrigin } from "@/api/server-origin";
import { useAsync } from "@/hooks/use-async";
import { fetchResidencyChoice, type ResidencyChoice } from "@/features/residencies/api";
import { ResidencySelect } from "@/features/residencies/components/residency-select";

/**
 * The CLI's `project create` command, naming this console's server, with its
 * copy button: how a project is created, wherever the console says so.
 *
 * On a deployment with cells (`features/residencies/model.ts`) a region picker
 * comes first, and the command carries the cell chosen as `--residency`. The
 * console holds no credential that could create the project itself (Console
 * ADR 0002), so the choice travels in the command: the CLI checks it against
 * the cells the platform lists and creates the project as the person signed
 * in to it, which is why the picker says to sign in there first. It starts
 * from the personal team's default region, else the platform's default cell.
 * The console's screens are behind sign-in, so the picker is only ever shown
 * to a person who is signed in. Without cells there is no picker and no flag.
 *
 * Wraps rather than scrolls: a `--server` origin can outrun its box, and the
 * button copies the command whole either way. `wrap-anywhere` breaks at a
 * space first, so the origin stays in one piece unless it is longer than a
 * line.
 */
export function ProjectCreateCommand() {
  // Decoration, never a gate: the command shows at once, and a failed read
  // leaves it without a region (`fetchResidencies`).
  const choice = useAsync(fetchResidencyChoice, null, []);
  const [picked, setPicked] = useState<string>();
  const residency = choice ? (picked ?? choice.initial) : undefined;
  const command = cliProjectCreate(serverOrigin(), residency);

  return (
    <div className="flex flex-col gap-4">
      {choice && <RegionField choice={choice} value={residency} onValueChange={setPicked} />}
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
          label="Copy the project create command"
          size="sm"
          onCopied={() =>
            trackEvent("copied_command", { page: "projects", snippet: "project_create" })
          }
        />
      </div>
    </div>
  );
}

/** The new project's region: where its data is kept, which never changes once it is made. */
function RegionField({
  choice,
  value,
  onValueChange,
}: {
  choice: ResidencyChoice;
  value: string | undefined;
  onValueChange: (residency: string) => void;
}) {
  const id = useId();
  return (
    <Field>
      <FieldLabel htmlFor={id}>Region</FieldLabel>
      <ResidencySelect
        id={id}
        residencies={choice.residencies}
        value={value}
        onValueChange={onValueChange}
        className="w-full"
      />
      <p className="text-xs leading-4 text-muted-foreground">
        Where the project’s data is kept; it stays there. The CLI creates the project as you, so
        sign in with <InlineCode>{CLI_LOGIN}</InlineCode> first.
      </p>
    </Field>
  );
}
