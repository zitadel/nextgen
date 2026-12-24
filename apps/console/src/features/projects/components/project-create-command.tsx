import { useId, useState } from "react";

import { cliProjectCreate } from "@/components/cli-hint";
import { MONO_VALUE } from "@/components/typography";
import { CopyButton } from "@/components/ui/copy-button";
import { Field, FieldLabel } from "@/components/ui/field";
import { trackEvent } from "@/addon/analytics";
import { serverOrigin } from "@/api/server-origin";
import { useAsync } from "@/hooks/use-async";
import { fetchResidencies } from "@/features/residencies/api";
import { DataLocation } from "@/features/residencies/components/data-location";
import { ResidencySelect } from "@/features/residencies/components/residency-select";
import { cellLabel, hasCells, type Residency } from "@/features/residencies/model";

/**
 * The CLI's `project create` command, naming this console's server, with its
 * copy button: how a project is created, wherever the console says so.
 *
 * On a deployment with cells (`features/residencies/model.ts`) a region picker
 * comes first, and the command carries the cell chosen as `--residency`. The
 * console holds no credential that could create the project itself (Console
 * ADR 0002), so the choice travels in the command, and the CLI checks it
 * against the cells the platform lists. The picker starts empty: a region is
 * required and never changes, so nothing is chosen for the person. Until they
 * choose, the command names none, and the CLI asks for it. Without cells
 * there is no picker and no flag.
 *
 * Wraps rather than scrolls: a `--server` origin can outrun its box, and the
 * button copies the command whole either way. `wrap-anywhere` breaks at a
 * space first, so the origin stays in one piece unless it is longer than a
 * line.
 */
export function ProjectCreateCommand() {
  // Decoration, never a gate: the command shows at once, and a failed read
  // leaves it without a region (`fetchResidencies`).
  const residencies = useAsync(fetchResidencies, [], []) ?? [];
  const [residency, setResidency] = useState<string>();
  const command = cliProjectCreate(serverOrigin(), residency);

  return (
    <div className="flex flex-col gap-4">
      {hasCells(residencies) && (
        <RegionField residencies={residencies} value={residency} onValueChange={setResidency} />
      )}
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

/**
 * The new project's region, which never changes once it is made, with what is
 * kept there and what the platform keeps wherever the project is.
 */
function RegionField({
  residencies,
  value,
  onValueChange,
}: {
  residencies: readonly Residency[];
  value: string | undefined;
  onValueChange: (residency: string) => void;
}) {
  const id = useId();
  return (
    <Field>
      <FieldLabel htmlFor={id}>Region</FieldLabel>
      <ResidencySelect
        id={id}
        residencies={residencies}
        value={value}
        onValueChange={onValueChange}
        className="w-full"
      />
      {value && <DataLocation region={cellLabel(value, residencies)} residencies={residencies} />}
      <p className="text-xs leading-4 text-muted-foreground">
        Every project needs a region, and it can’t be changed later.
        {!value && " The command asks for it if you don’t choose one here."}
      </p>
    </Field>
  );
}
