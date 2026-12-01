import type { ReactNode } from "react";
import { Tile, Tiles } from "./feature-sections";
import { LoginPreview } from "./showcase/login-preview";
import { revisionRuns } from "./showcase/runs";
import {
  RECORDED_FIELDS,
  SCHEMA_PATH,
  schemaView,
  signUpScreen,
} from "./showcase/schema-playground";
import { MOVE_DRY_RUN, PARTNER_REVISIONS, SAM, USER_TYPES } from "./showcase/user-types";

// User management's pictures: stills, two or three a section, each read
// from the page's recorded runs (showcase/schema-playground.ts,
// showcase/user-types.ts, showcase/runs.ts). One ink: what a run added
// stands in the primary ink behind a plus, the rest is quiet.

// A card inside a tile: a window's surface with no title bar.
const CARD = "rounded-xl border border-window-border bg-window shadow-(--window-shadow)";
// The files' and the terminal's type.
const CODE = "font-mono text-xs leading-5";

/** The fields: the schema file where the run changed it, and the sign-up that asks for them. */
export function FieldsPictures() {
  const screen = signUpScreen(RECORDED_FIELDS);
  return (
    <Tiles columns="2-1">
      <Tile
        lead="A schema in your repo."
        line="A field is a few lines of JSON Schema: its format, and whether it is required or unique."
        cut
      >
        <div className={`${CARD} ${CODE} mx-auto max-w-xl overflow-hidden`}>
          <p className="truncate border-window-border border-b px-5 py-3 text-text-muted">
            {SCHEMA_PATH}
          </p>
          <div className="py-4">
            {schemaView(RECORDED_FIELDS).map((line) => {
              const indent = /^\s*/.exec(line.text)?.[0] ?? "";
              return (
                <div
                  key={`${line.kind} ${line.field ?? ""} ${line.text}`}
                  className={`grid grid-cols-[1ch_minmax(0,1fr)] gap-x-3 px-5 ${
                    line.kind === "added" ? "text-text-primary" : "text-text-muted"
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
                    {indent}
                    <span className={line.kind === "removed" ? "line-through" : ""}>
                      {line.text.slice(indent.length)}
                    </span>
                  </span>
                </div>
              );
            })}
          </div>
        </div>
      </Tile>
      <Tile
        lead="Sign-up follows."
        line="The login asks for the fields you added, and checks them."
        cut
      >
        {/* A still: the login's own atoms, not to be typed in here. */}
        <div
          role="img"
          aria-label="The sign-up, asking for the email and the company"
          className="mx-auto max-w-sm"
        >
          <div inert>
            <LoginPreview
              screens={[
                { ...screen, fields: screen.fields.map((field) => ({ ...field, marked: false })) },
              ]}
              bare
            />
          </div>
        </div>
      </Tile>
    </Tiles>
  );
}

// A way to sign in as a small mark: a key for the passkey, the dots a
// password field shows for the password.
const METHOD_MARK: Record<string, ReactNode> = {
  Passkey: (
    <>
      <circle cx="5.5" cy="8" r="2.75" stroke="currentColor" strokeWidth="1.4" />
      <path
        d="M8.25 8h5.25M11.5 8v2.25M13.5 8v1.5"
        stroke="currentColor"
        strokeWidth="1.4"
        strokeLinecap="round"
      />
    </>
  ),
  Password: (
    <>
      <circle cx="3.5" cy="8" r="1.4" fill="currentColor" />
      <circle cx="8" cy="8" r="1.4" fill="currentColor" />
      <circle cx="12.5" cy="8" r="1.4" fill="currentColor" />
    </>
  ),
};

// What each type's caption says, by `objectType`: only what the run's files show.
const TYPE_CAPTIONS: Record<string, { lead: string; line: string }> = {
  "human-user": {
    lead: "The one you start with.",
    line: "Setup writes it: an email, and a passkey or a password to sign in.",
  },
  partner: {
    lead: "One for your partners.",
    line: "They give their company too, and sign in with a password only.",
  },
};

/** The user types: each one's sign-up in outline over its ways to sign in, and room for the next. */
export function TypesPictures() {
  return (
    <Tiles columns="1-1-1">
      {USER_TYPES.map((type) => (
        <Tile
          key={type.objectType}
          lead={TYPE_CAPTIONS[type.objectType]?.lead ?? ""}
          line={TYPE_CAPTIONS[type.objectType]?.line ?? ""}
        >
          <div className="mx-auto flex h-48 max-w-xs flex-col gap-5">
            <p className="font-mono text-sm text-text-primary leading-6">{type.objectType}</p>
            <div
              role="img"
              aria-label={`Its sign-up asks for ${type.signUp.fields.map((field) => field.label).join(" and ")}`}
              className="flex flex-col gap-2.5"
            >
              {type.signUp.fields.map((field) => (
                <span
                  key={field.label}
                  aria-hidden="true"
                  className="flex h-10 items-center rounded-md border border-border-secondary/70 px-3 text-sm text-text-muted"
                >
                  {field.label}
                </span>
              ))}
            </div>
            <p className="flex flex-wrap items-center gap-2">
              <span className="sr-only">Signs in with </span>
              {type.methods.map((method) => (
                <span
                  key={method}
                  className="inline-flex items-center gap-1.5 rounded-full bg-tint/10 py-1 pr-3 pl-2.5 text-text-primary text-xs leading-5"
                >
                  <svg aria-hidden="true" viewBox="0 0 16 16" fill="none" className="size-3.5">
                    {METHOD_MARK[method]}
                  </svg>
                  {method}
                </span>
              ))}
            </p>
          </div>
        </Tile>
      ))}
      <Tile lead="And the next one." line="Another kind of user is one more schema file.">
        <div className="mx-auto flex h-48 max-w-xs items-center justify-center rounded-xl border border-border-secondary/70 border-dashed">
          <svg
            aria-hidden="true"
            viewBox="0 0 16 16"
            fill="none"
            className="size-5 text-text-muted"
          >
            <path
              d="M8 3v10M3 8h10"
              stroke="currentColor"
              strokeWidth="1.4"
              strokeLinecap="round"
            />
          </svg>
        </div>
      </Tile>
    </Tiles>
  );
}

/** Sam, the made-up partner, as rows: the attributes the run printed, an added one behind a plus. */
function SamRows({ attributes, added }: { attributes: Record<string, string>; added?: string }) {
  return (
    <dl className="flex flex-col gap-1.5 text-[0.8125rem] leading-5">
      {Object.entries(attributes).map(([name, value]) => (
        <div key={name} className="flex justify-between gap-4">
          <dt className={`font-mono ${name === added ? "text-text-primary" : "text-text-muted"}`}>
            {name === added && (
              <>
                <span aria-hidden="true">+ </span>
                <span className="sr-only">Added: </span>
              </>
            )}
            {name}
          </dt>
          <dd
            className={`min-w-0 truncate ${name === added ? "text-text-primary" : "text-text-secondary"}`}
          >
            {value}
          </dd>
        </div>
      ))}
    </dl>
  );
}

/** The revisions: the partner type's two as stops on a rail, and Sam moved to the second. */
export function RevisionsPictures() {
  return (
    <Tiles columns="2-1">
      <Tile
        lead="Every change is a new revision."
        line="The partner type gained a region. Revision 1 is still there, and so is everyone on it."
      >
        <ol className="grid gap-y-6 sm:grid-cols-3">
          {[...PARTNER_REVISIONS, undefined].map((revision, index) => (
            <li key={revision?.id ?? "next"} className="relative pt-8 pr-4">
              <span
                aria-hidden="true"
                className={`absolute top-[5px] left-0 h-px w-full ${
                  index === 0
                    ? "bg-linear-to-r from-step-start to-step-end"
                    : index === 1
                      ? "bg-linear-to-r from-step-end to-step-end/20"
                      : "bg-linear-to-r from-step-end/20 to-transparent"
                }`}
              />
              <span
                aria-hidden="true"
                className={`absolute top-0 left-0 size-[11px] rounded-full border-2 bg-background ${
                  index === 0
                    ? "border-step-start"
                    : index === 1
                      ? "border-step-end"
                      : "border-border-secondary border-dashed"
                }`}
              />
              {revision ? (
                <>
                  <p className="font-heading text-lg text-text-primary leading-7">
                    Revision {index + 1}
                  </p>
                  <p className="mt-3 flex flex-wrap gap-1.5">
                    {revision.fields.map((field) => (
                      <span
                        key={field}
                        className={`rounded-md px-2 py-0.5 font-mono text-xs leading-5 ${
                          field === revision.added
                            ? "bg-tint/15 text-text-primary"
                            : "bg-tint/[0.06] text-text-secondary"
                        }`}
                      >
                        {field === revision.added && (
                          <>
                            <span aria-hidden="true">+ </span>
                            <span className="sr-only">Added: </span>
                          </>
                        )}
                        {field}
                      </span>
                    ))}
                  </p>
                </>
              ) : (
                <p className="font-heading text-lg text-text-muted leading-7">Your next change</p>
              )}
            </li>
          ))}
        </ol>
      </Tile>
      <Tile
        lead="People move when you say."
        line="Sam stayed on revision 1 until moved, after a dry run."
      >
        <div className={`${CARD} mx-auto max-w-[19rem] px-5 py-4`}>
          <p className="flex items-baseline justify-between gap-4 leading-6">
            <span className="text-text-primary">Sam</span>
            <span className="text-sm text-text-muted">Revision 2</span>
          </p>
          <div className="mt-3">
            <SamRows attributes={SAM.after} added="region" />
          </div>
          <p className="mt-4 border-window-border border-t pt-3 text-text-muted text-xs leading-5">
            Dry run: <span className="text-text-secondary">{MOVE_DRY_RUN}</span>
          </p>
        </div>
      </Tile>
    </Tiles>
  );
}

/**
 * Managing users: the run's own commands in the terminal, and the same user
 * as a row, as the console's Users screen lists people (apps/console's
 * features/users: a table, Add user, and Delete on each row). The row is
 * drawn for the page from the run, not a screenshot.
 */
export function ManagePictures() {
  const runs = revisionRuns.slice(-2);
  // The identifier first, as a list of people leads with who they are.
  const { email, ...rest } = SAM.after;
  const row = { email, ...rest };
  return (
    <Tiles columns="1-1">
      <Tile
        lead="In the terminal."
        line="Create, list, update and delete users with a command each, yourself or through your agent."
        cut
      >
        <div className={`${CARD} ${CODE} flex flex-col gap-3 px-5 py-4`}>
          {runs.map(({ command, output }) => (
            <div key={command}>
              <p className="text-text-primary [overflow-wrap:anywhere]">
                <span aria-hidden="true" className="select-none text-text-muted">
                  ${" "}
                </span>
                {command}
              </p>
              {output.map((line) => (
                <p key={line} className="text-text-muted [overflow-wrap:anywhere]">
                  {line}
                </p>
              ))}
            </div>
          ))}
        </div>
      </Tile>
      <Tile
        lead="In the console."
        line="The same users in a table: add one, change one, delete one."
        cut
      >
        <div className={`${CARD} overflow-hidden`}>
          <p className="flex items-center justify-between gap-4 border-window-border border-b px-5 py-3">
            <span className="text-sm text-text-primary leading-6">Users</span>
            <span className="rounded-md bg-text-primary px-2.5 py-1 font-semibold text-background text-xs leading-4">
              Add user
            </span>
          </p>
          <table className="w-full text-left text-xs leading-5">
            <thead>
              <tr className="text-text-muted">
                {Object.keys(row).map((name) => (
                  <th key={name} className="px-5 pt-3 pb-2 font-mono font-normal">
                    {name}
                  </th>
                ))}
                <th className="px-5 pt-3 pb-2 font-mono font-normal">type</th>
              </tr>
            </thead>
            <tbody>
              <tr className="border-window-border border-t text-text-secondary">
                {Object.entries(row).map(([name, value]) => (
                  <td key={name} className="whitespace-nowrap px-5 py-3">
                    {value}
                  </td>
                ))}
                <td className="px-5 py-3 font-mono">partner</td>
              </tr>
            </tbody>
          </table>
          <div className="h-24 border-window-border border-t" />
        </div>
      </Tile>
    </Tiles>
  );
}
