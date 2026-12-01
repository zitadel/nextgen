"use client";

import { useId, useState } from "react";
import { CommandWords } from "./command-line";
import { dryRunCommand } from "./commands";
import { CHECK, CONTROL } from "./playground";
import { BrowserFrame } from "./showcase/browser-frame";
import { LoginPreview } from "./showcase/login-preview";
import {
  type DiffLine,
  diffs,
  dryRun,
  type Field,
  FORMATS,
  type Format,
  IDENTIFIER,
  nameProblem,
  RECORDED_FIELDS,
  signUpScreen,
} from "./showcase/schema-playground";
import { WINDOW_INSET, Window } from "./window";

/** One file's diff against setup's: added lines green, removed ones struck through in red. */
function Diff({ path, lines }: { path: string; lines: readonly DiffLine[] }) {
  return (
    <Window title={path}>
      <div className="py-3 font-mono text-[0.6875rem] leading-5">
        {lines.length === 0 ? (
          <p className={`text-text-muted ${WINDOW_INSET}`}>As setup wrote it.</p>
        ) : (
          lines.map((line, index) =>
            line.kind === "gap" ? (
              <p
                // biome-ignore lint/suspicious/noArrayIndexKey: the lines of one diff, worked out afresh
                key={index}
                aria-hidden="true"
                className={`text-text-muted ${WINDOW_INSET}`}
              >
                ⋯
              </p>
            ) : (
              <div
                // biome-ignore lint/suspicious/noArrayIndexKey: the lines of one diff, worked out afresh
                key={index}
                className={`grid grid-cols-[1.5ch_minmax(0,1fr)] gap-x-2 ${WINDOW_INSET} ${
                  line.kind === "added"
                    ? "bg-diff-added-surface text-diff-added"
                    : line.kind === "removed"
                      ? "bg-diff-removed-surface text-diff-removed"
                      : "text-(--zl-shiki-foreground)"
                }`}
              >
                <span aria-hidden="true" className="select-none">
                  {line.kind === "added" ? "+" : line.kind === "removed" ? "-" : " "}
                </span>
                <span className="whitespace-pre-wrap break-words">
                  {line.kind !== "context" && (
                    <span className="sr-only">
                      {line.kind === "added" ? "Added: " : "Removed: "}
                    </span>
                  )}
                  {/^\s*/.exec(line.text)?.[0]}
                  <span className={line.kind === "removed" ? "line-through" : ""}>
                    {line.text.trimStart()}
                  </span>
                </span>
              </div>
            ),
          )
        )}
      </div>
    </Window>
  );
}

/** One field in the editor: its name, its format, its marks, and the way to remove it. */
function FieldRow({
  field,
  problem,
  onChange,
  onRemove,
}: {
  field: Field;
  problem?: string;
  onChange: (field: Field) => void;
  onRemove?: () => void;
}) {
  const id = useId();
  const locked = field === IDENTIFIER;
  const check = (key: "required" | "unique" | "asked", label: string) => (
    <label className="flex cursor-pointer items-center gap-1.5 text-text-secondary text-xs leading-5">
      <input
        type="checkbox"
        checked={field[key]}
        disabled={locked}
        onChange={(event) => onChange({ ...field, [key]: event.target.checked })}
        className={`${CHECK} disabled:cursor-default`}
      />
      {label}
    </label>
  );
  return (
    <li className={`flex flex-col gap-2 py-3 ${WINDOW_INSET}`}>
      <div className="flex items-center gap-2">
        <label htmlFor={`${id}-name`} className="sr-only">
          Field name
        </label>
        <input
          id={`${id}-name`}
          type="text"
          value={field.name}
          readOnly={locked}
          spellCheck={false}
          autoComplete="off"
          aria-invalid={problem ? true : undefined}
          aria-describedby={problem ? `${id}-problem` : undefined}
          onChange={(event) => onChange({ ...field, name: event.target.value.trim() })}
          className={`min-w-0 flex-1 ${CONTROL} ${locked ? "border-transparent bg-transparent px-0" : ""}`}
        />
        <label htmlFor={`${id}-format`} className="sr-only">
          Format of {field.name || "the field"}
        </label>
        <select
          id={`${id}-format`}
          value={field.format}
          disabled={locked}
          onChange={(event) => onChange({ ...field, format: event.target.value as Format })}
          className={CONTROL}
        >
          {FORMATS.map((format) => (
            <option key={format} value={format}>
              {format}
            </option>
          ))}
        </select>
        {onRemove ? (
          <button
            type="button"
            onClick={onRemove}
            aria-label={`Remove ${field.name || "the field"}`}
            className="flex size-7 shrink-0 items-center justify-center rounded-md text-text-muted transition-colors hover:bg-tint/10 hover:text-text-primary focus-visible:outline-2 focus-visible:outline-text-primary motion-reduce:transition-none"
          >
            <svg aria-hidden="true" viewBox="0 0 16 16" fill="none" className="size-3.5">
              <path
                d="M4 4l8 8M12 4l-8 8"
                stroke="currentColor"
                strokeWidth="1.5"
                strokeLinecap="round"
              />
            </svg>
          </button>
        ) : (
          <span className="size-7 shrink-0" />
        )}
      </div>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
        {check("required", "Required")}
        {check("unique", "Unique")}
        {check("asked", "At sign-up")}
        {locked && (
          <span className="text-[0.6875rem] text-text-muted leading-5">The identifier</span>
        )}
      </div>
      {problem && (
        <p id={`${id}-problem`} className="text-diff-removed text-xs leading-5">
          {problem}
        </p>
      )}
    </li>
  );
}

/**
 * User management's playground: the user schema as fields to edit (their
 * name, format, whether each is required, unique and asked at sign-up), the
 * schema file and the sign-up step as a diff against setup's, the sign-up
 * the login would show, live from its atoms, and the dry run's answer. It
 * opens, server-rendered, on the recorded run; every edit is worked out by
 * showcase/schema-playground.ts' rules. On a phone: the editor and its diff,
 * the sign-up, then the dry run.
 */
export function SchemaPlaygroundFrame() {
  const [fields, setFields] = useState<Field[]>([...RECORDED_FIELDS]);
  const problems = fields.map((_, index) => nameProblem(fields, index));
  const named = problems.every((problem) => problem === undefined);
  const answer = dryRun(fields);

  const set = (index: number, field: Field) =>
    setFields((current) => current.map((old, at) => (at === index ? field : old)));
  const add = () =>
    setFields((current) => {
      let n = current.length;
      while (current.some((field) => field.name === `field${n}`)) n++;
      return [
        ...current,
        { name: `field${n}`, format: "text", required: false, unique: false, asked: true },
      ];
    });

  return (
    <div className="flex flex-col gap-4">
      {/* On a phone: the editor, the sign-up, the dry run, then the files.
          From a tablet up: the editor over the files, the sign-up beside
          them, and the dry run under both. */}
      <div className="grid gap-4 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)] md:items-start">
        <div className="min-w-0 md:col-start-1 md:row-start-1">
          <Window title="human-user · fields">
            <ul aria-label="The user schema's fields" className="divide-y divide-window-border">
              {fields.map((field, index) => (
                <FieldRow
                  // biome-ignore lint/suspicious/noArrayIndexKey: a row's place is its identity while its name is typed
                  key={index}
                  field={field}
                  problem={problems[index]}
                  onChange={(next) => set(index, field === IDENTIFIER ? IDENTIFIER : next)}
                  onRemove={
                    field === IDENTIFIER
                      ? undefined
                      : () => setFields((current) => current.filter((_, at) => at !== index))
                  }
                />
              ))}
            </ul>
            <div className={`border-window-border border-t py-2.5 ${WINDOW_INSET}`}>
              <button
                type="button"
                onClick={add}
                className="rounded-md px-1 text-text-secondary text-xs leading-6 transition-colors hover:text-text-primary focus-visible:outline-2 focus-visible:outline-text-primary motion-reduce:transition-none"
              >
                + Add a field
              </button>
            </div>
          </Window>
        </div>
        <div className="order-last flex min-w-0 flex-col gap-4 md:order-none md:col-start-1 md:row-start-2">
          {diffs(fields).map((file) => (
            <Diff key={file.path} path={file.path} lines={file.lines} />
          ))}
        </div>
        <div className="min-w-0 md:sticky md:top-24 md:col-start-2 md:row-span-2 md:row-start-1">
          <BrowserFrame url="localhost:3000/register" showResult>
            <LoginPreview screens={[signUpScreen(fields)]} reserve="27rem" />
          </BrowserFrame>
        </div>
        <div
          aria-live="polite"
          className="min-w-0 md:col-span-2 rounded-xl border border-window-border bg-window px-4 py-3 font-mono text-[0.6875rem] leading-5 shadow-(--window-shadow) sm:text-xs"
        >
          <p className="text-text-primary">
            <span aria-hidden="true" className="select-none text-text-muted">
              ${" "}
            </span>
            <CommandWords command={dryRunCommand} />
          </p>
          {named ? (
            answer.lines.map((line) => (
              <p
                key={line}
                className={`whitespace-pre-wrap break-words ${answer.ok ? "text-text-muted" : "text-diff-removed"}`}
              >
                {line}
              </p>
            ))
          ) : (
            <p className="font-sans text-text-muted">Give every field a name first.</p>
          )}
        </div>
      </div>
      <p className="text-pretty text-text-muted text-xs leading-5">
        As it opens, a recorded run with CLI 0.10.0. Edit it, and the files, the sign-up and the dry
        run follow Zitadel's rules.
      </p>
    </div>
  );
}
