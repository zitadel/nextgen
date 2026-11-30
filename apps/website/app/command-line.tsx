import { Fragment, type ReactNode } from "react";
import { type Placement, snippetOf } from "./analytics";
import { CopyButton } from "./copy-button";
import { Unbroken } from "./sections";

// A line's copy button shows on hover and focus, and always on touch screens.
const LINE_COPY =
  "opacity-0 transition-opacity group-hover:opacity-100 focus-visible:opacity-100 [@media(pointer:coarse)]:opacity-100";

/** A command that wraps between words, never at the hyphens of a flag. */
export function Words({ text }: { text: string }) {
  return text.split(" ").map((word, index) => (
    // biome-ignore lint/suspicious/noArrayIndexKey: the words of a fixed command, never reordered
    <Fragment key={index}>
      {index > 0 && " "}
      <span className="whitespace-nowrap">{word}</span>
    </Fragment>
  ));
}

// A command's words, quietly told apart: the program and its subcommands in
// the line's own ink, a flag and the shell's `&&` and `<` a step back, and
// what the reader passes, a flag's value, a quoted string or a
// <placeholder>, in the strings' colour of the docs' syntax theme
// (globals.css, code.tsx).
const FLAG = "text-text-secondary";
const VALUE = "text-(--zl-shiki-token-string)";
const OPERATOR = new Set(["&&", "<", ">", "|"]);

// Where a word may break: after a list's commas, and in a box too narrow for
// a package, an address or a path, after its slashes, or for a filter, after
// its field's `=`.
const COMMAS = /(?<=,)/;
const SLASHES = /(?<=\/)(?=[^/])/;
const COMMAS_AND_SLASHES = /(?<=,)|(?<=\/)(?=[^/])|(?<==)(?=.)/;

/**
 * A line of what a command printed, which may break after an address's or a
 * path's slashes, but never at a hyphen.
 */
export function OutputLine({ text }: { text: string }) {
  return text.split(SLASHES).map((part, index) => (
    // biome-ignore lint/suspicious/noArrayIndexKey: the parts of a fixed line, never reordered
    <Fragment key={index}>
      {index > 0 && <wbr />}
      <Unbroken text={part} />
    </Fragment>
  ));
}

/**
 * A command, its words coloured by what they are; wraps as Words does, a
 * quoted string between its own words, and a list of values after its
 * commas. With `slashes`, for a box narrower than a window (a transcript's
 * runs), a package, an address or a path may also break after its slashes,
 * and a filter after its field's `=`.
 */
export function CommandWords({ command, slashes = false }: { command: string; slashes?: boolean }) {
  let afterFlag = false;
  return (command.match(/'[^']*'|"[^"]*"|\S+/g) ?? []).map((word, index) => {
    const operator = OPERATOR.has(word);
    const flag = word.startsWith("-") || operator;
    const value = !flag && (afterFlag || /^<.+>$/.test(word) || /^["']/.test(word));
    afterFlag = flag && !operator && !word.includes("=");
    return (
      // biome-ignore lint/suspicious/noArrayIndexKey: the words of a fixed command, never reordered
      <Fragment key={index}>
        {index > 0 && " "}
        <span className={flag ? FLAG : value ? VALUE : undefined}>
          {word.split(slashes && !flag ? COMMAS_AND_SLASHES : COMMAS).map((part, at) => (
            // biome-ignore lint/suspicious/noArrayIndexKey: the parts of a fixed word, never reordered
            <Fragment key={at}>
              {at > 0 && <wbr />}
              {part.split(" ").map((piece, step) => (
                // biome-ignore lint/suspicious/noArrayIndexKey: the words of a fixed string, never reordered
                <Fragment key={step}>
                  {step > 0 && " "}
                  <span className="whitespace-nowrap">{piece}</span>
                </Fragment>
              ))}
            </Fragment>
          ))}
        </span>
      </Fragment>
    );
  });
}

/**
 * A command at its prompt with its copy button, in every window that shows
 * one. A line too long for a phone wraps under its command, not its $.
 * `children` stands in for the command while it is typed out
 * (terminal-card.tsx); `end` adds a control before the copy button, and
 * `pinned` shows the copy button always, for a list of steps to copy one by
 * one. `placement` is where the line sits, which a copy reports
 * (analytics.ts). With `ask`, it is an ask at your agent's prompt (›), not a
 * command at the shell's, and stays plain words. The prompt is muted.
 */
export function CommandLine({
  command,
  placement,
  children,
  end,
  pinned = false,
  ask = false,
}: {
  command: string;
  placement: Placement;
  children?: ReactNode;
  end?: ReactNode;
  pinned?: boolean;
  ask?: boolean;
}) {
  const snippet = snippetOf(command);
  return (
    <div className="group -mx-2 flex items-start gap-2 rounded-md px-2 transition-colors hover:bg-tint/[0.04]">
      <span className="flex-1 pl-[2ch] -indent-[2ch] text-text-primary">
        <span aria-hidden="true" className="select-none text-text-muted">
          {ask ? "› " : "$ "}
        </span>
        {children ?? (ask ? <Words text={command} /> : <CommandWords command={command} />)}
      </span>
      {/* Centered on the first line of the command, whatever its height. */}
      <span className="my-[calc((1lh_-_1.75rem)/2)] flex shrink-0 items-center gap-2">
        {end}
        <CopyButton
          text={command}
          label={command}
          event={snippet && { snippet, placement }}
          className={pinned ? "" : LINE_COPY}
        />
      </span>
    </div>
  );
}
