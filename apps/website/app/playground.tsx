"use client";

import { Fragment, type ReactNode } from "react";
import { WINDOW_INSET, Window } from "./window";

// What the feature pages' playgrounds share (mapping-frame.tsx,
// schema-playground-frame.tsx): their controls, a check box, and JSON as
// the docs colour it.

/** A text box or select inside a playground's window. */
export const CONTROL =
  "rounded-md border border-border-primary bg-background px-2 py-1 font-mono text-text-primary text-xs leading-5 outline-none transition-colors focus-visible:outline-2 focus-visible:outline-text-primary focus-visible:outline-offset-1 disabled:opacity-40 motion-reduce:transition-none";
export const CHECK =
  "size-4 shrink-0 cursor-pointer accent-text-primary focus-visible:outline-2 focus-visible:outline-text-primary focus-visible:outline-offset-2";

/** A JSON value, coloured as the docs' code is: keys, strings, and true or false. */
export function JsonText({ value }: { value: unknown }) {
  const lines = JSON.stringify(value, null, 2).split("\n");
  return lines.map((line, index) => (
    // biome-ignore lint/suspicious/noArrayIndexKey: the lines of one rendering, never reordered
    <Fragment key={index}>
      {index > 0 && "\n"}
      {line.split(/("(?:[^"\\]|\\.)*"(?:\s*:)?|\btrue\b|\bfalse\b)/).map((part, at) => {
        if (part.endsWith(":"))
          return (
            // biome-ignore lint/suspicious/noArrayIndexKey: the tokens of one line
            <Fragment key={at}>
              <span className="text-(--zl-shiki-token-keyword)">{part.slice(0, -1)}</span>:
            </Fragment>
          );
        if (part.startsWith('"'))
          return (
            // biome-ignore lint/suspicious/noArrayIndexKey: the tokens of one line
            <span key={at} className="text-(--zl-shiki-token-string)">
              {part}
            </span>
          );
        if (part === "true" || part === "false")
          return (
            // biome-ignore lint/suspicious/noArrayIndexKey: the tokens of one line
            <span key={at} className="text-(--zl-shiki-token-constant)">
              {part}
            </span>
          );
        return part;
      })}
    </Fragment>
  ));
}

/** A window of JSON, its lines wrapping inside it. */
export function JsonWindow({ title, children }: { title: ReactNode; children: ReactNode }) {
  return (
    <Window title={title}>
      <pre
        className={`whitespace-pre-wrap break-words py-4 font-mono text-(--zl-shiki-foreground) text-[0.6875rem] leading-5 sm:text-xs ${WINDOW_INSET}`}
      >
        <code>{children}</code>
      </pre>
    </Window>
  );
}
