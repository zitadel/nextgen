// What User management's pictures of the fields read
// (user-management-pictures.tsx): for a set of fields, the schema file, the
// sign-up it asks with and the dry run's answer. The page shows User
// management's recorded run (showcase/runs.ts): setup's schema with the company added,
// required and asked at sign-up. Everything else is worked out here by the
// rules the docs state (apps/docs/content/docs/guides/edit-login-flow.mdx;
// packages/config/defaults/README-schemas.md), and the spec checks it
// against the run and the dry runs recorded beside it.

import type { FileDiff } from "./company-diff";
import { labelOf } from "./property-label";
import type { Screen } from "./types";

/**
 * A field's format: none, or one of the standard ones the server enforces
 * (README-schemas.md), each the input type the login draws for it
 * (apps/api/internal/domain/flow_field_resolver_schema.go).
 */
export const FORMATS = ["text", "email", "uri", "uuid", "date", "date-time"] as const;
export type Format = (typeof FORMATS)[number];

/** One field of the user schema as the editor holds it. */
export type Field = {
  name: string;
  format: Format;
  required: boolean;
  unique: boolean;
  /** Asked on the sign-up step (the register step's `fields`). */
  asked: boolean;
  description?: string;
};

/** The identifier setup writes: required, unique, asked, and not to be edited. */
export const IDENTIFIER: Field = {
  name: "email",
  format: "email",
  required: true,
  unique: true,
  asked: true,
  description: "The user's email address.",
};

/** The recorded run's fields: setup's email, then the company it added and required. */
export const RECORDED_FIELDS: readonly Field[] = [
  IDENTIFIER,
  {
    name: "company",
    format: "text",
    required: true,
    unique: false,
    asked: true,
    description: "The company the user works for.",
  },
];

// .zitadel/schemas/default-human-user.json as setup wrote it, before the run.
const SETUP_SCHEMA = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "description": "The default editable schema for human users.",
  "kind": "user-schema",
  "metaSchema": "https://zitadel.com/schemas/v1/user-schema.json",
  "objectType": "human-user",
  "properties": {
    "email": {
      "description": "The user's email address.",
      "format": "email",
      "type": "string",
      "x-unique": "project"
    }
  },
  "required": [
    "email"
  ],
  "title": "DefaultHumanUserSchema",
  "type": "object",
  "x-auth-methods": {
    "passkey": {
      "enabled": true
    },
    "password": {
      "enabled": true
    }
  },
  "x-identifier": "email"
}`;

// The register step of .zitadel/flows/default-login.json as setup wrote it
// (its lines 59 to 89), the part the sign-up's fields change.
const SETUP_REGISTER = `    {
      "actions": [
        {
          "kind": "submit",
          "name": "submit",
          "primary": true,
          "text_key": "register.action.password"
        },
        {
          "kind": "navigate",
          "name": "sign_in",
          "primary": false,
          "text_key": "register.action.sign_in.link"
        }
      ],
      "fields": [
        "email"
      ],
      "name": "register",
      "transitions": {
        "sign_in": {
          "purpose": "login"
        },
        "submit": {
          "target": "register-password"
        },
        "user_already_exists": {
          "target": "password"
        }
      }
    },`;

export const SCHEMA_PATH = ".zitadel/schemas/default-human-user.json";
export const FLOW_PATH = ".zitadel/flows/default-login.json";

/** The schema file for `fields`, written as setup and the run wrote theirs. */
export function schemaText(fields: readonly Field[]): string {
  const schema = JSON.parse(SETUP_SCHEMA) as Record<string, unknown>;
  schema.properties = Object.fromEntries(
    fields.map((field) => [
      field.name,
      {
        ...(field.description && { description: field.description }),
        ...(field.format !== "text" && { format: field.format }),
        type: "string",
        ...(field.unique && { "x-unique": "project" }),
      },
    ]),
  );
  schema.required = fields.filter((field) => field.required).map((field) => field.name);
  return JSON.stringify(schema, null, 2);
}

/** The register step for `fields`: the ones asked at sign-up, in order. */
export function registerText(fields: readonly Field[]): string {
  const asked = fields.filter((field) => field.asked).map((field) => `        "${field.name}"`);
  return SETUP_REGISTER.replace(/("fields": \[\n)[\s\S]*?(\n {6}\],)/, `$1${asked.join(",\n")}$2`);
}

/** A line of a diff, or the break between two hunks. */
export type DiffLine = FileDiff["lines"][number] | { kind: "gap"; text: "" };

/**
 * The lines that changed between `before` and `after`, as `git diff` shows
 * them: each run of changes with up to `context` unchanged lines around it
 * (git's three), runs closer than that joined, a removed line before the
 * one that replaced it. With an endless `context`, the whole file, changed
 * or not.
 */
export function lineDiff(before: string, after: string, context = 3): DiffLine[] {
  const a = before.split("\n");
  const b = after.split("\n");
  // lcs(i, j): the longest common run of a[i..] and b[j..], row by row.
  const width = b.length + 1;
  const table = new Array<number>((a.length + 1) * width).fill(0);
  const lcs = (i: number, j: number) => table[i * width + j] ?? 0;
  for (let i = a.length - 1; i >= 0; i--) {
    for (let j = b.length - 1; j >= 0; j--) {
      table[i * width + j] =
        a[i] === b[j] ? lcs(i + 1, j + 1) + 1 : Math.max(lcs(i + 1, j), lcs(i, j + 1));
    }
  }
  const ops: FileDiff["lines"] = [];
  let i = 0;
  let j = 0;
  while (i < a.length || j < b.length) {
    if (i < a.length && j < b.length && a[i] === b[j]) {
      ops.push({ kind: "context", text: a[i] ?? "" });
      i++;
      j++;
    } else if (j >= b.length || (i < a.length && lcs(i + 1, j) >= lcs(i, j + 1))) {
      ops.push({ kind: "removed", text: a[i] ?? "" });
      i++;
    } else {
      ops.push({ kind: "added", text: b[j] ?? "" });
      j++;
    }
  }
  if (context === Number.POSITIVE_INFINITY) return ops;
  const changed = ops.flatMap((op, index) => (op.kind === "context" ? [] : [index]));
  const keep = new Set<number>();
  for (const index of changed) {
    for (let k = Math.max(0, index - context); k <= Math.min(ops.length - 1, index + context); k++)
      keep.add(k);
  }
  const lines: DiffLine[] = [];
  let last = -1;
  for (let index = 0; index < ops.length; index++) {
    if (!keep.has(index)) continue;
    if (last >= 0 && index > last + 1) lines.push({ kind: "gap", text: "" });
    const op = ops[index];
    if (op) lines.push(op);
    last = index;
  }
  return lines;
}

/** Each file's diff against setup's, for `fields`. */
export function diffs(fields: readonly Field[]): { path: string; lines: DiffLine[] }[] {
  return [
    { path: SCHEMA_PATH, lines: lineDiff(SETUP_SCHEMA, schemaText(fields)) },
    { path: FLOW_PATH, lines: lineDiff(SETUP_REGISTER, registerText(fields)) },
  ];
}

/** A line of the schema file as the page's picture shows it, a property's lines naming their field. */
export type SchemaLine = FileDiff["lines"][number] & { field?: string };

/**
 * The schema file for `fields` from its properties to its required list,
 * the part a field changes: every line, marked as git would against
 * setup's file, and each line of a property's block naming its field, so
 * the picture can tell where a field stands in the file.
 */
export function schemaView(fields: readonly Field[]): SchemaLine[] {
  const lines = lineDiff(SETUP_SCHEMA, schemaText(fields), Number.POSITIVE_INFINITY).flatMap(
    (line) => (line.kind === "gap" ? [] : [line]),
  );
  const start = lines.findIndex((line) => line.text === '  "properties": {');
  const required = lines.findIndex((line) => line.text === '  "required": [');
  const end = lines.findIndex((line, index) => index > required && line.text === "  ],");
  let field: string | undefined;
  return lines.slice(start, end + 1).map((line) => {
    // A removed line is setup's, not the file's: it belongs to no block.
    if (line.kind === "removed") return line;
    field = /^ {4}"(.+)": \{$/.exec(line.text)?.[1] ?? field;
    const named = field ? { ...line, field } : line;
    if (/^ {4}\},?$/.test(line.text)) field = undefined;
    return named;
  });
}

/** What the recorded dry run said with nothing wrong: it deploys the project's four resources. */
export const WOULD_DEPLOY =
  "Would deploy 4 resources (dry run) · project proj_01M8QB197MHYTXTGTZSMQKZNAA on localhost:8080";

/**
 * The dry run's answer for `fields`, as the recorded runs printed it. A
 * required field no step asks for stops it, naming every such field in
 * alphabetical order (edit-login-flow.mdx); with none, it would deploy the
 * project's four resources, whatever fields are added, unique or asked.
 */
export function dryRun(fields: readonly Field[]): { ok: boolean; lines: readonly string[] } {
  const unasked = fields
    .filter((field) => field.required && !field.asked)
    .map((field) => field.name)
    .sort();
  if (unasked.length === 0) return { ok: true, lines: [WOULD_DEPLOY] };
  return {
    ok: false,
    lines: [
      "Error: Configuration validation failed (1 issue):",
      `  - ${FLOW_PATH}: required fields [${unasked.join(" ")}] in user schema are missing in the flow definition steps (E_VALIDATION)`,
      "Fix the files named above and rerun; no changes were made.",
    ],
  };
}

// The message the property-name meta-schema gives a bad name
// (.zitadel/meta/property-name.json, x-zitadel-pattern-message).
const NAME_RULE = "must not be empty or contain a .";

/** What is wrong with a field's name before any dry run, or nothing. */
export function nameProblem(fields: readonly Field[], index: number): string | undefined {
  const name = fields[index]?.name ?? "";
  if (name === "" || name.includes(".")) return `A field's name ${NAME_RULE}`;
  if (fields.findIndex((field) => field.name === name) !== index)
    return "Each field needs its own name.";
  return undefined;
}

// The input the login draws for each format (flow_field_resolver_schema.go).
const INPUT: Record<Format, NonNullable<Screen["fields"][number]["type"]>> = {
  text: "text",
  email: "email",
  uri: "url",
  uuid: "text",
  date: "date",
  "date-time": "date_time",
};

/**
 * The sign-up screen for `fields`: setup's register step, its fields the
 * ones asked, in order, each labelled with its name made readable, starred
 * when required, and ringed when the run or an edit added it.
 */
export function signUpScreen(fields: readonly Field[]): Screen {
  return {
    title: "Create your account",
    subtitle: "Enter your details to get started",
    fields: fields
      .filter((field) => field.asked)
      .map((field) => ({
        label: labelOf(field.name),
        type: INPUT[field.format],
        ...(field.format === "email" && { placeholder: "you@example.com" }),
        required: field.required,
        marked: field.name !== IDENTIFIER.name,
      })),
    action: "Continue with password",
    nav: { lead: "Already have an account? ", link: "Sign in" },
  };
}
