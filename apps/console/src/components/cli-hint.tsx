import type { ReactNode } from "react";

import { DEFAULT_SERVER } from "@zitadel/config/server";

import { CopyButton } from "@/components/ui/copy-button";
import { InlineCode } from "@/components/ui/inline-code";
import { cn } from "@/lib/utils";

/**
 * The CLI the footers tell an operator to run (decisions log D0b): the
 * published package, invoked without installing it, from npm's `latest` tag
 * (docs/adrs/074-preview-releases-on-0x.md).
 */
export const CLI = "npx @zitadel/cli@latest";

/** `deploy`: publishes the local definitions to the project as a release. */
export const CLI_DEPLOY = `${CLI} deploy`;

/** `variable set`: enters or changes a project's variables and secrets. */
export const CLI_VARIABLE_SET = `${CLI} variable set`;

/**
 * The origin the `project create` command shows: a common dev server URL,
 * which the reader replaces with their app's own.
 */
export const EXAMPLE_ORIGIN = "http://localhost:3000";

/**
 * `project create`: creates a project for the app in the current directory
 * and writes its keys there. It names the server unless that is the CLI's
 * default: the CLI takes its server from `--server`, `ZITADEL_SERVER` or
 * `zitadel.json` and otherwise the hosted default, and never finds a running
 * local server by itself. A local server is recognised by its URL, so the
 * project is attached to the local admin's team as with `--server local`.
 * With a residency, the project is created in that cell, as the person
 * signed in to the CLI (root ADR 103 §11).
 */
export function cliProjectCreate(server: string, residency?: string): string {
  const command = `${CLI} project create --origin ${EXAMPLE_ORIGIN}`;
  const named = server === DEFAULT_SERVER ? command : `${command} --server ${server}`;
  return residency ? `${named} --residency ${residency}` : named;
}

/** `login`: signs the person in to the CLI, which a command that acts as them needs. */
export const CLI_LOGIN = `${CLI} login`;

/**
 * How to change what a panel shows from the CLI: one sentence, and under it
 * the command with its copy button.
 *
 * Stacked rather than inline so a narrow panel wraps nothing mid-sentence: the
 * command sits on its own line at every width and wraps inside its chip only
 * where the panel is narrower than the command. The caller places it (a ruled
 * footer, a panel's last section) through `className`.
 */
export function CliHint({
  children,
  command,
  className,
}: {
  /** The sentence that says what the command is for. */
  children: ReactNode;
  command: string;
  className?: string;
}) {
  return (
    <div
      className={cn(
        "flex flex-col items-start gap-1 text-xs leading-4 text-muted-foreground",
        className,
      )}
    >
      <p>{children}</p>
      <InlineCode className="max-w-full gap-2">
        <span className="min-w-0 wrap-anywhere">{command}</span>
        <CopyButton value={command} label={`Copy ${command}`} className="shrink-0" />
      </InlineCode>
    </div>
  );
}

/** What a panel whose content is deployed says in its hint. */
export const CLI_DEPLOY_HINT = "Edit locally and deploy via CLI.";

/**
 * A CLI command set inline in a sentence, as in an empty state. `leading-4` is
 * restated: a font size merges the chip's own line height away, and the chip
 * then takes the sentence's and stands taller than its line. A flag stays in
 * one piece: a line may otherwise end after either of its leading hyphens.
 */
export function CliCommand({ children }: { children: string }) {
  return (
    <InlineCode className="text-[10px] leading-4">
      <span>
        {children.split(/(--[\w-]+)/).map((part) =>
          part.startsWith("--") ? (
            <span key={part} className="whitespace-nowrap">
              {part}
            </span>
          ) : (
            part
          ),
        )}
      </span>
    </InlineCode>
  );
}
