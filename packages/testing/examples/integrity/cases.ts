import { cpSync, mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { BACKOFFICE_ORIGIN, type Answer, type Demo, MAIN_ORIGIN } from "./demo";

/** The integrity mode the demo project runs in on this branch. */
export const mode: "off" | "validate_on_save" | "pinned_logins" = "validate_on_save";

const FLOW_SCHEMA_URI = "https://zitadel.com/schemas/v1/flow-definition.json";
const FLOWS = ["main-login", "backoffice-login"] as const;

interface Failure {
  resource: string;
  rule: string;
  field?: string;
  message: string;
}

/** The failures of a refusal, empty for any other answer. */
function failuresOf(answer: Answer): Failure[] {
  return answer.body?.details?.details?.failures ?? [];
}

/** Whether a refusal names exactly these flows, each with the rule. */
function names(answer: Answer, flows: readonly string[], rule: string): boolean {
  const failures = failuresOf(answer);
  const named = [...new Set(failures.map((failure) => failure.resource))].sort();
  const wanted = flows.map((flow) => `flow_definition/${flow}`).sort();
  return (
    answer.status === 422 &&
    answer.body?.code === "integrity.would_break" &&
    JSON.stringify(named) === JSON.stringify(wanted) &&
    failures.every((failure) => failure.rule === rule)
  );
}

/** What a refusal named, for the summary. */
function got(answer: Answer): string {
  const failures = failuresOf(answer)
    .map(
      (failure) => `${failure.resource}:${failure.rule}${failure.field ? `:${failure.field}` : ""}`,
    )
    .join(", ");
  return failures === "" ? String(answer.status) : `${answer.status} ${failures}`;
}

/** The fixture's schema with one more property, required or not. */
function schemaWith(demo: Demo, properties: Record<string, boolean>, without: string[] = []) {
  const schema = demo.document("schemas", "end-user");
  for (const [name, required] of Object.entries(properties)) {
    schema.properties[name] = { type: "string", description: `The user's ${name}.` };
    if (required) {
      schema.required.push(name);
    }
  }
  for (const name of without) {
    delete schema.properties[name];
    schema.required = schema.required.filter((field: string) => field !== name);
  }
  return schema;
}

/** A fixture flow whose sign-up steps also collect the fields. */
function flowCollecting(demo: Demo, name: string, fields: string[]) {
  const flow = demo.document("flows", name);
  for (const step of flow.steps) {
    if (step.name === "register" || step.name === "register-sso") {
      step.fields.push(...fields);
    }
  }
  return flow;
}

/**
 * The acceptance cases of "validate every save", in order. Every save is
 * either live at once or refused with the resources it would break.
 */
export async function cases(demo: Demo): Promise<void> {
  demo.step("Setup: apply the fixture folder");
  const applied = await demo.call("POST", "/apply", { bundle: demo.bundle() });
  demo.expect("setup: the fixture is live", applied.status === 200, got(applied));
  const firstVersion: string = applied.body?.version;

  demo.step("Case 1: add required field company to end-user");
  const one = await demo.call("POST", "/schemas", schemaWith(demo, { company: true }));
  demo.expect(
    "case 1: 422, both flows, required_field_not_collected",
    names(one, FLOWS, "required_field_not_collected"),
    got(one),
  );

  demo.step("Case 2: add company as optional");
  const two = await demo.call("POST", "/schemas", schemaWith(demo, { company: false }));
  demo.expect("case 2: saved", two.status === 201, got(two));

  demo.step("Case 3: add company to the sign-up step of both flows, one save each");
  for (const name of FLOWS) {
    const three = await demo.call("POST", "/flow_definitions", {
      schema_uri: FLOW_SCHEMA_URI,
      flow_definition: flowCollecting(demo, name, ["company"]),
    });
    demo.expect(`case 3: saved for ${name}`, three.status === 201, got(three));
  }

  demo.step("Case 4: make company required");
  const four = await demo.call("POST", "/schemas", schemaWith(demo, { company: true }));
  demo.expect("case 4: saved", four.status === 201, got(four));

  demo.step("Case 9: after case 4, start a sign-up on each origin");
  for (const [origin, flow] of [
    [MAIN_ORIGIN, "main-login"],
    [BACKOFFICE_ORIGIN, "backoffice-login"],
  ] as const) {
    const started = await demo.call(
      "POST",
      "/flows",
      { purpose: "register", flow_definition_name: flow },
      { origin },
    );
    demo.expect(
      `case 9: the sign-up step on ${origin} asks for company`,
      started.status === 201 && JSON.stringify(started.body?.step ?? {}).includes("company"),
      String(started.status),
    );
  }

  demo.step("Case 5: set mfa_enabled: true");
  const five = await demo.call("POST", "/policies", {
    policy: "authentication",
    config: { mfa_enabled: true },
  });
  demo.expect(
    "case 5: 422, main-login only",
    names(five, ["main-login"], "second_factor_missing"),
    got(five),
  );

  demo.step("Case 6: remove name from the schema");
  const six = await demo.call("POST", "/schemas", schemaWith(demo, { company: true }, ["name"]));
  demo.expect(
    "case 6: 422, both flows, unknown_field",
    names(six, FLOWS, "unknown_field"),
    got(six),
  );

  demo.step("Case 7: apply a folder that adds a required field and collects it in both flows");
  const bundle = {
    ...demo.bundle(),
    schemas: [schemaWith(demo, { company: true, department: true })],
    flow_definitions: FLOWS.map((name) => flowCollecting(demo, name, ["company", "department"])),
  };
  const dry = await demo.call("POST", "/apply", { bundle, dry_run: true });
  demo.expect(
    "case 7: the dry run passes and writes nothing",
    dry.status === 200 && dry.body?.live === false,
    got(dry),
  );
  const seven = await demo.call("POST", "/apply", { bundle });
  demo.expect("case 7: 200", seven.status === 200 && seven.body?.live === true, got(seven));

  demo.step("Case 8: save with a stale expected_version");
  const eight = await demo.call("POST", `/policies?expected_version=${firstVersion}`, {
    policy: "authentication",
    config: { mfa_enabled: false },
  });
  demo.expect(
    "case 8: 409 naming the current version",
    eight.status === 409 &&
      eight.body?.code === "integrity.version_conflict" &&
      eight.body?.details?.details?.version === seven.body?.version,
    got(eight),
  );

  demo.step("CLI: one file. zitadel apply <file> adds a required field to the schema alone");
  const folder = mkdtempSync(join(tmpdir(), "integrity-demo-"));
  cpSync(demo.fixture, folder, { recursive: true });
  const schemaFile = join(folder, ".zitadel", "schemas", "end-user.json");
  const edited = JSON.parse(readFileSync(schemaFile, "utf8"));
  edited.properties.team = { type: "string", description: "The user's team." };
  edited.required.push("team");
  writeFileSync(schemaFile, `${JSON.stringify(edited, null, 2)}\n`);
  const refused = await demo.cli(
    ["apply", ".zitadel/schemas/end-user.json", "--non-interactive"],
    folder,
  );
  demo.expect(
    "cli: apply <file> is refused: no flow collects the field yet",
    refused.exitCode !== 0 &&
      refused.output.includes("required_field_not_collected") &&
      refused.output.includes("flow_definition/main-login") &&
      refused.output.includes("flow_definition/backoffice-login"),
    `exit ${refused.exitCode}`,
  );

  demo.step(
    "CLI: the whole folder. zitadel apply sends the same schema with flows that collect the field",
  );
  for (const name of FLOWS) {
    const flowFile = join(folder, ".zitadel", "flows", `${name}.json`);
    const flow = JSON.parse(readFileSync(flowFile, "utf8"));
    for (const step of flow.steps) {
      if (step.name === "register" || step.name === "register-sso") {
        step.fields.push("team");
      }
    }
    writeFileSync(flowFile, `${JSON.stringify(flow, null, 2)}\n`);
  }
  const together = await demo.cli(["apply", "--non-interactive"], folder);
  demo.expect(
    "cli: apply on the folder is accepted: the files are checked together and saved together",
    together.exitCode === 0 && together.output.includes("Saved. Live now."),
    `exit ${together.exitCode}`,
  );

  demo.step("CLI: zitadel apply --dry-run, then zitadel apply, on the fixture folder");
  const checked = await demo.cli(["apply", "--dry-run", "--non-interactive"]);
  demo.expect(
    "cli: apply --dry-run validates and writes nothing",
    checked.exitCode === 0 && checked.output.includes("Nothing was saved"),
    `exit ${checked.exitCode}`,
  );
  const saved = await demo.cli(["apply", "--non-interactive"]);
  demo.expect(
    "cli: apply prints Saved. Live now.",
    saved.exitCode === 0 && saved.output.includes("Saved. Live now."),
    `exit ${saved.exitCode}`,
  );
  const hidden = await demo.cli(["--help"]);
  demo.expect(
    "cli: help lists apply and leaves deploy, release and deployment out",
    /^\s*apply\b/m.test(hidden.output) && !/^\s*(deploy|release|deployment)\b/m.test(hidden.output),
    "see above",
  );
}
