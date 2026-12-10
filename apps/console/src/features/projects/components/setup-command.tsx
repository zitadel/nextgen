import { useId, useState } from "react";

import { cliSetup } from "@/components/cli-hint";
import { MONO_VALUE } from "@/components/typography";
import { CopyButton } from "@/components/ui/copy-button";
import { Field, FieldDescription, FieldLabel } from "@/components/ui/field";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { trackEvent } from "@/addon/analytics";
import { serverOrigin } from "@/api/server-origin";
import { DOCS_URL } from "@/lib/docs";

import { useResidencies } from "../residencies";

/**
 * The CLI's `setup` command, naming this console's server, with its copy
 * button: how a project is created, wherever the console says so.
 *
 * Where the server needs to know where a new project's data is kept (Zitadel
 * Cloud), a picker above the command names the residency, and the command
 * appears once the person has picked one. Nothing is preselected: the choice
 * cannot be changed later, and where the person sits says little about where
 * their users are. A self-hosted server offers none, so nothing is shown.
 *
 * Wraps rather than scrolls: a `--server` origin can outrun its box, and the
 * button copies the command whole either way. `wrap-anywhere` breaks at a
 * space first, so the origin stays in one piece unless it is longer than a
 * line.
 */
export function SetupCommand() {
  const offered = useResidencies();
  const [picked, setPicked] = useState<string>();
  const pickerId = useId();
  const required = offered?.required === true && offered.residencies.length > 0;
  // One residency is no choice: it is named without asking.
  const only =
    required && offered.residencies.length === 1 ? offered.residencies[0]?.id : undefined;
  const residency = required ? (picked ?? only) : undefined;
  const command = cliSetup(serverOrigin(), residency);
  const waiting = required && !residency;

  return (
    <div className="flex flex-col gap-3">
      {required && (
        <Field>
          <FieldLabel htmlFor={pickerId}>Data residency</FieldLabel>
          <Select value={residency ?? ""} onValueChange={setPicked}>
            <SelectTrigger id={pickerId} className="w-full">
              <SelectValue placeholder="Choose where your users’ data is kept" />
            </SelectTrigger>
            <SelectContent position="popper" sideOffset={4} align="start">
              {offered.residencies.map(({ id, name }) => (
                <SelectItem key={id} value={id}>
                  {name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <FieldDescription>
            Where the project’s data is kept. Choose by where your users are, not by where you are.
            It can’t be changed later: to keep the data elsewhere, create a new project there. Your
            own console account is not part of this.{" "}
            <a
              href={`${DOCS_URL}/concepts/data-residency`}
              target="_blank"
              rel="noreferrer"
              className="underline underline-offset-2"
            >
              What a residency covers
            </a>
          </FieldDescription>
        </Field>
      )}
      {waiting ? (
        <p className="rounded-md border border-dashed border-border px-3 py-2 text-sm text-muted-foreground">
          Choose a data residency to get the command.
        </p>
      ) : (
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
      )}
    </div>
  );
}
