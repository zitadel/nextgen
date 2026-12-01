import { describe, expect, it } from "vitest";

import { FLOW_DIFF, SCHEMA_DIFF } from "./company-diff";
import {
  diffs,
  dryRun,
  type Field,
  lineDiff,
  nameProblem,
  RECORDED_FIELDS,
  schemaText,
  schemaView,
  signUpScreen,
  WOULD_DEPLOY,
} from "./schema-playground";
import { registrationWithRequiredCompany } from "./sessions";

// The schema file the recorded run committed, word for word.
const RECORDED_SCHEMA = `{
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
    },
    "company": {
      "description": "The company the user works for.",
      "type": "string"
    }
  },
  "required": [
    "email",
    "company"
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

const withFields = (...more: Field[]): Field[] => [...RECORDED_FIELDS, ...more];
const company = RECORDED_FIELDS[1] as Field;

describe("the recorded run", () => {
  it("writes the schema file the run committed", () => {
    expect(schemaText(RECORDED_FIELDS)).toBe(RECORDED_SCHEMA);
  });

  it("diffs both files as the run's git diff did", () => {
    const [schema, flow] = diffs(RECORDED_FIELDS);
    expect(schema?.lines).toEqual(SCHEMA_DIFF.lines);
    expect(flow?.lines).toEqual(FLOW_DIFF.lines);
  });

  it("asks for the email and the company at sign-up, as the deployed login did", () => {
    const shown = signUpScreen(RECORDED_FIELDS).fields.map(({ label, required, marked }) => ({
      label,
      required,
      marked,
    }));
    const recorded = registrationWithRequiredCompany.after.screens[0]?.fields.map((field) => ({
      label: field.label,
      required: field.required,
      marked: "marked" in field ? field.marked : false,
    }));
    expect(shown).toEqual(recorded);
  });

  it("would deploy the project's four resources", () => {
    expect(dryRun(RECORDED_FIELDS)).toEqual({ ok: true, lines: [WOULD_DEPLOY] });
  });
});

describe("dryRun", () => {
  // Each against the dry runs recorded beside the run (showcase/runs.ts).
  it("would deploy with a date field added and asked", () => {
    const startDate: Field = {
      name: "startDate",
      format: "date",
      required: false,
      unique: false,
      asked: true,
    };
    expect(dryRun(withFields(startDate)).lines).toEqual([WOULD_DEPLOY]);
  });

  it("would deploy with the company unique", () => {
    expect(dryRun([RECORDED_FIELDS[0] as Field, { ...company, unique: true }]).ok).toBe(true);
  });

  it("refuses a required field no step asks for", () => {
    expect(dryRun([RECORDED_FIELDS[0] as Field, { ...company, asked: false }]).lines).toEqual([
      "Error: Configuration validation failed (1 issue):",
      "  - .zitadel/flows/default-login.json: required fields [company] in user schema are missing in the flow definition steps (E_VALIDATION)",
      "Fix the files named above and rerun; no changes were made.",
    ]);
  });

  it("names every such field in alphabetical order", () => {
    const fields: Field[] = [
      RECORDED_FIELDS[0] as Field,
      { ...company, asked: false },
      { name: "aRegion", format: "text", required: true, unique: false, asked: false },
    ];
    expect(dryRun(fields).lines[1]).toContain("required fields [aRegion company] in user schema");
  });
});

describe("lineDiff", () => {
  it("shows nothing for an unchanged file", () => {
    expect(lineDiff("a\nb", "a\nb")).toEqual([]);
  });

  it("breaks between changes far apart", () => {
    const before = ["1", "2", "3", "4", "5", "6", "7", "8", "9", "10"].join("\n");
    const after = before.replace("1", "one").replace("10", "ten");
    expect(lineDiff(before, after).filter((line) => line.kind === "gap")).toHaveLength(1);
  });
});

describe("schemaView", () => {
  it("shows the recorded file from its properties to its required list", () => {
    const view = schemaView(RECORDED_FIELDS);
    expect(view[0]?.text).toBe('  "properties": {');
    expect(view.at(-1)?.text).toBe("  ],");
    // Without setup's lines, it is the committed file's own text.
    const kept = view.filter((line) => line.kind !== "removed").map((line) => line.text);
    expect(schemaText(RECORDED_FIELDS)).toContain(kept.join("\n"));
  });

  it("names the field of every line of a property's block", () => {
    const view = schemaView(RECORDED_FIELDS);
    const of = (name: string) => view.filter((line) => line.field === name).map((l) => l.text);
    expect(of("email")[0]).toBe('    "email": {');
    expect(of("email").at(-1)).toBe("    },");
    expect(of("company")).toEqual([
      '    "company": {',
      '      "description": "The company the user works for.",',
      '      "type": "string"',
      "    }",
    ]);
    expect(view.find((line) => line.text === '  "required": [')?.field).toBeUndefined();
  });

  it("marks what the run added and leaves setup's lines unmarked", () => {
    const view = schemaView(RECORDED_FIELDS);
    expect(view.find((line) => line.text === '    "company": {')?.kind).toBe("added");
    expect(view.find((line) => line.text === '    "email": {')?.kind).toBe("context");
  });
});

describe("nameProblem", () => {
  it("refuses an empty name, a dot and a name already taken", () => {
    const blank: Field = { ...company, name: "" };
    expect(nameProblem([RECORDED_FIELDS[0] as Field, blank], 1)).toMatch(/must not be empty/);
    expect(nameProblem([RECORDED_FIELDS[0] as Field, { ...company, name: "a.b" }], 1)).toMatch(
      /contain a \./,
    );
    expect(nameProblem([...RECORDED_FIELDS, { ...company }], 2)).toBe(
      "Each field needs its own name.",
    );
    expect(nameProblem(RECORDED_FIELDS, 1)).toBeUndefined();
  });
});
